#include "ui_internal.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define MDI_CLOSE "\xF3\xB0\x85\x96" /* U+F0156 */

typedef struct {
    bool open;
    bool controls_built;
    bool info_built;
    ui_sheet_kind_t last_kind;
    char *last_name;
    int32_t last_swatch_count;
    int32_t last_preset_count;
    bool last_can_toggle;
    int32_t last_level_steps;
    uint64_t last_info_hash;

    int32_t screen_w;
    int32_t screen_h;
    int32_t inner_w;

    lv_obj_t *root;
    lv_obj_t *panel;
    lv_obj_t *scroller;
    lv_obj_t *body;

    lv_obj_t *hdr_bubble;
    lv_obj_t *hdr_icon;
    lv_obj_t *hdr_name;
    lv_obj_t *hdr_since;

    lv_obj_t *controls_box;
    lv_obj_t *big_val_lbl;
    lv_obj_t *big_unit_lbl;
    ui_sheet_controls_t *controls;

    lv_obj_t *info_box;
    lv_obj_t *weather_sky;
} sheet_ctx_t;

static void panel_translate_y_exec_cb(void *obj, int32_t v) {
    lv_obj_set_style_translate_y((lv_obj_t *)obj, v, 0);
}

static void scrim_bg_opa_exec_cb(void *obj, int32_t v) {
    lv_obj_set_style_bg_opa((lv_obj_t *)obj, (lv_opa_t)v, 0);
}

static uint64_t fnv_bytes(uint64_t h, const void *data, size_t len) {
    const uint8_t *p = (const uint8_t *)data;
    for (size_t i = 0; i < len; i++) {
        h ^= (uint64_t)p[i];
        h *= 1099511628211ull;
    }
    return h;
}

static uint64_t fnv_str(uint64_t h, const char *s) {
    const char *v = ui_str(s);
    return fnv_bytes(h, v, strlen(v) + 1);
}

static uint64_t sheet_info_hash(const ui_sheet_t *s) {
    uint64_t h = 14695981039346656037ull;
    uint8_t flags = (uint8_t)((s->loading ? 1u : 0u) | (s->has_graph ? 2u : 0u));
    h = fnv_bytes(h, &flags, sizeof(flags));
    h = fnv_str(h, s->graph_low);
    h = fnv_str(h, s->graph_high);

    if (s->has_graph && s->graph.seg_count > 0 && s->graph.segs) {
        h = fnv_bytes(h, &s->accent, sizeof(s->accent));
        h = fnv_bytes(h, &s->graph.start_x, sizeof(s->graph.start_x));
        h = fnv_bytes(h, &s->graph.start_y, sizeof(s->graph.start_y));
        h = fnv_bytes(h, &s->graph.seg_count, sizeof(s->graph.seg_count));
        h = fnv_bytes(h, s->graph.segs, (size_t)s->graph.seg_count * sizeof(ui_cubic_seg_t));
    }

    int32_t tl_cnt = s->timeline ? s->timeline_count : 0;
    h = fnv_bytes(h, &tl_cnt, sizeof(tl_cnt));
    for (int32_t i = 0; i < tl_cnt; i++) {
        h = fnv_bytes(h, &s->timeline[i].start, sizeof(s->timeline[i].start));
        h = fnv_bytes(h, &s->timeline[i].fraction, sizeof(s->timeline[i].fraction));
        h = fnv_bytes(h, &s->timeline[i].color, sizeof(s->timeline[i].color));
    }

    int32_t gt_cnt = s->graph_times ? s->graph_time_count : 0;
    h = fnv_bytes(h, &gt_cnt, sizeof(gt_cnt));
    for (int32_t i = 0; i < gt_cnt; i++) {
        h = fnv_bytes(h, &s->graph_times[i].x, sizeof(s->graph_times[i].x));
        h = fnv_str(h, s->graph_times[i].text);
    }

    int32_t det_cnt = s->details ? s->detail_count : 0;
    h = fnv_bytes(h, &det_cnt, sizeof(det_cnt));
    for (int32_t i = 0; i < det_cnt; i++) {
        h = fnv_str(h, s->details[i].label);
        h = fnv_str(h, s->details[i].value);
    }
    return h;
}

static void sheet_reset_closed(sheet_ctx_t *ctx) {
    if (!ctx) {
        return;
    }
    ctx->open = false;
    ctx->controls_built = false;
    ctx->info_built = false;
    ctx->weather_sky = NULL;
    ctx->big_val_lbl = NULL;
    ctx->big_unit_lbl = NULL;
    if (ctx->panel) {
        lv_anim_delete(ctx->panel, NULL);
        lv_obj_set_style_translate_y(ctx->panel, 0, 0);
    }
    if (ctx->root) {
        lv_anim_delete(ctx->root, NULL);
        lv_obj_set_style_bg_opa(ctx->root, 153, 0);
    }
    ui_sheet_controls_stop_anims(ctx->controls);
    if (ctx->controls_box) {
        lv_obj_clean(ctx->controls_box);
    }
    ui_sheet_controls_free(ctx->controls);
    ctx->controls = NULL;
    if (ctx->info_box) {
        lv_obj_clean(ctx->info_box);
    }
    if (ctx->root) {
        lv_obj_set_hidden(ctx->root, true);
    }
}

static void sheet_delete_cb(lv_event_t *e) {
    sheet_ctx_t *ctx = (sheet_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    ui_sheet_controls_free(ctx->controls);
    ctx->controls = NULL;
    free(ctx->last_name);
    ctx->last_name = NULL;
    free(ctx);
}

static void sheet_close_now(sheet_ctx_t *ctx) {
    if (!ctx) {
        return;
    }
    sheet_reset_closed(ctx);
    ui_push_simple(UI_EVENT_SHEET_CLOSED);
}

static void scrim_click_cb(lv_event_t *e) {
    sheet_ctx_t *ctx = (sheet_ctx_t *)lv_event_get_user_data(e);
    if (ctx && lv_event_get_target_obj(e) == ctx->root) {
        sheet_close_now(ctx);
    }
}

static void close_btn_click_cb(lv_event_t *e) {
    sheet_ctx_t *ctx = (sheet_ctx_t *)lv_event_get_user_data(e);
    sheet_close_now(ctx);
}

static lv_obj_t *make_section_box(lv_obj_t *parent, int32_t width, int32_t pad_row) {
    lv_obj_t *box = lv_obj_create(parent);
    lv_obj_remove_style_all(box);
    lv_obj_set_size(box, width, LV_SIZE_CONTENT);
    lv_obj_set_layout(box, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(box, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(box, pad_row, 0);
    ui_set_scrollable(box, false);
    return box;
}

static void build_big_value(sheet_ctx_t *ctx, const ui_sheet_t *s) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_t *row = lv_obj_create(ctx->controls_box);
    lv_obj_remove_style_all(row);
    lv_obj_set_size(row, ctx->inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);
    lv_obj_set_style_pad_column(row, ui_S(sc, 2.0f), 0);
    ui_set_scrollable(row, false);

    ctx->big_val_lbl = ui_make_label(row, s->value, f->display_sb,
                                     s->available ? UI_COL_TEXT : UI_COL_FAINT);
    lv_obj_set_style_text_letter_space(ctx->big_val_lbl, -ui_S(sc, 1.5f), 0);

    bool has_unit = (s->unit && s->unit[0] != '\0');
    ctx->big_unit_lbl = ui_make_label(row, has_unit ? s->unit : "", f->value, UI_COL_MUTED);
    lv_obj_set_style_pad_top(ctx->big_unit_lbl, ui_S(sc, 6.0f), 0);
    lv_obj_set_hidden(ctx->big_unit_lbl, !has_unit);
}

lv_obj_t *ui_sheet_create(lv_obj_t *parent) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t scr_w = lv_obj_get_width(parent);
    int32_t scr_h = lv_obj_get_height(parent);
    if (scr_w <= 0) scr_w = ui_S(sc, 432.0f);
    if (scr_h <= 0) scr_h = ui_S(sc, 898.0f);

    int32_t pad_h = ui_S(sc, 18.0f);
    int32_t inner_w = scr_w - 2 * pad_h;
    if (inner_w < ui_S(sc, 120.0f)) {
        inner_w = ui_S(sc, 120.0f);
    }

    lv_obj_t *obj = lv_obj_create(parent);
    lv_obj_remove_style_all(obj);
    lv_obj_set_size(obj, scr_w, scr_h);
    lv_obj_set_style_bg_color(obj, ui_color(UI_COL_SCRIM), 0);
    lv_obj_set_style_bg_opa(obj, 153, 0); /* 60% opacity */
    lv_obj_set_clickable(obj, true);
    ui_set_scrollable(obj, false);

    sheet_ctx_t *ctx = (sheet_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->root = obj;
    ctx->screen_w = scr_w;
    ctx->screen_h = scr_h;
    ctx->inner_w = inner_w;
    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, scrim_click_cb, LV_EVENT_CLICKED, ctx);
    lv_obj_add_event_cb(obj, sheet_delete_cb, LV_EVENT_DELETE, ctx);

    /* Bottom drawer */
    int32_t bw = ui_S(sc, 1.0f);
    if (bw < 1) bw = 1;
    ctx->panel = lv_obj_create(obj);
    lv_obj_remove_style_all(ctx->panel);
    lv_obj_set_size(ctx->panel, scr_w, scr_h - ui_S(sc, 70.0f));
    lv_obj_align(ctx->panel, LV_ALIGN_BOTTOM_MID, 0, ui_S(sc, 24.0f));
    lv_obj_set_style_radius(ctx->panel, ui_S(sc, 28.0f), 0);
    lv_obj_set_style_bg_color(ctx->panel, ui_color(UI_COL_SHEET), 0);
    lv_obj_set_style_bg_opa(ctx->panel, LV_OPA_COVER, 0);
    lv_obj_set_style_border_width(ctx->panel, bw, 0);
    lv_obj_set_style_border_color(ctx->panel, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_border_opa(ctx->panel, UI_OPA_LINE, 0);
    lv_obj_set_clickable(ctx->panel, true);
    ui_set_scrollable(ctx->panel, false);

    /* Scroller starts below top rounded corners */
    ctx->scroller = lv_obj_create(ctx->panel);
    lv_obj_remove_style_all(ctx->scroller);
    lv_obj_set_pos(ctx->scroller, 0, ui_S(sc, 14.0f));
    lv_obj_set_size(ctx->scroller, scr_w, scr_h - ui_S(sc, 84.0f));
    lv_obj_set_scroll_dir(ctx->scroller, LV_DIR_VER);
    lv_obj_set_scrollbar_mode(ctx->scroller, LV_SCROLLBAR_MODE_OFF);
    ui_set_scrollable(ctx->scroller, false);

    ctx->body = lv_obj_create(ctx->scroller);
    lv_obj_remove_style_all(ctx->body);
    lv_obj_set_size(ctx->body, scr_w, LV_SIZE_CONTENT);
    lv_obj_set_style_pad_left(ctx->body, pad_h, 0);
    lv_obj_set_style_pad_right(ctx->body, pad_h, 0);
    lv_obj_set_style_pad_top(ctx->body, 0, 0);
    lv_obj_set_style_pad_bottom(ctx->body, ui_S(sc, 36.0f), 0);
    lv_obj_set_style_pad_row(ctx->body, ui_S(sc, 16.0f), 0);
    lv_obj_set_layout(ctx->body, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->body, LV_FLEX_FLOW_COLUMN);
    ui_set_scrollable(ctx->body, false);

    /* 40x5px grab handle */
    int32_t hh = ui_S(sc, 5.0f);
    if (hh < 3) hh = 3;
    lv_obj_t *handle_row = lv_obj_create(ctx->body);
    lv_obj_remove_style_all(handle_row);
    lv_obj_set_size(handle_row, inner_w, hh);
    lv_obj_set_layout(handle_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(handle_row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(handle_row, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    ui_set_scrollable(handle_row, false);

    lv_obj_t *handle = lv_obj_create(handle_row);
    lv_obj_remove_style_all(handle);
    lv_obj_set_size(handle, ui_S(sc, 40.0f), hh);
    lv_obj_set_style_radius(handle, hh / 2, 0);
    lv_obj_set_style_bg_color(handle, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(handle, UI_OPA_HANDLE, 0);
    ui_set_scrollable(handle, false);

    /* Header row: 46px icon + name/since + 36px close */
    lv_obj_t *hdr = lv_obj_create(ctx->body);
    lv_obj_remove_style_all(hdr);
    lv_obj_set_size(hdr, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(hdr, ui_S(sc, 12.0f), 0);
    ui_set_scrollable(hdr, false);

    int32_t bub_sz = ui_S(sc, 46.0f);
    ctx->hdr_bubble = lv_obj_create(hdr);
    lv_obj_remove_style_all(ctx->hdr_bubble);
    lv_obj_set_size(ctx->hdr_bubble, bub_sz, bub_sz);
    lv_obj_set_style_radius(ctx->hdr_bubble, bub_sz / 2, 0);
    ui_set_scrollable(ctx->hdr_bubble, false);

    ctx->hdr_icon = ui_make_label(ctx->hdr_bubble, "", f->ico_24, UI_COL_MUTED);
    lv_obj_center(ctx->hdr_icon);

    lv_obj_t *title_col = lv_obj_create(hdr);
    lv_obj_remove_style_all(title_col);
    lv_obj_set_height(title_col, LV_SIZE_CONTENT);
    lv_obj_set_flex_grow(title_col, 1);
    lv_obj_set_layout(title_col, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(title_col, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(title_col, ui_S(sc, 2.0f), 0);
    ui_set_scrollable(title_col, false);

    ctx->hdr_name = ui_make_label(title_col, "", f->value_sb, UI_COL_TEXT);
    lv_obj_set_width(ctx->hdr_name, lv_pct(100));
    lv_label_set_long_mode(ctx->hdr_name, LV_LABEL_LONG_MODE_DOTS);

    ctx->hdr_since = ui_make_label(title_col, "", f->label, UI_COL_MUTED);
    lv_obj_set_width(ctx->hdr_since, lv_pct(100));
    lv_label_set_long_mode(ctx->hdr_since, LV_LABEL_LONG_MODE_DOTS);

    int32_t cls_sz = ui_S(sc, 36.0f);
    lv_obj_t *cls_btn = lv_obj_create(hdr);
    lv_obj_remove_style_all(cls_btn);
    lv_obj_set_size(cls_btn, cls_sz, cls_sz);
    lv_obj_set_style_radius(cls_btn, cls_sz / 2, 0);
    lv_obj_set_style_bg_color(cls_btn, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(cls_btn, UI_OPA_BORDER, 0);
    ui_set_press_feedback(cls_btn);
    lv_obj_set_clickable(cls_btn, true);
    ui_set_scrollable(cls_btn, false);
    lv_obj_add_event_cb(cls_btn, close_btn_click_cb, LV_EVENT_CLICKED, ctx);

    lv_obj_t *cls_ico = ui_make_label(cls_btn, MDI_CLOSE, f->ico_20, UI_COL_MUTED);
    lv_obj_center(cls_ico);

    /* Interactive controls and history/weather/details containers */
    ctx->controls_box = make_section_box(ctx->body, inner_w, ui_S(sc, 16.0f));
    ctx->info_box = make_section_box(ctx->body, inner_w, ui_S(sc, 16.0f));

    return obj;
}

void ui_sheet_update(lv_obj_t *obj, bool open, const ui_sheet_t *s) {
    if (!obj) {
        return;
    }
    sheet_ctx_t *ctx = (sheet_ctx_t *)lv_obj_get_user_data(obj);
    if (!ctx) {
        return;
    }

    if (!open || !s) {
        sheet_reset_closed(ctx);
        return;
    }

    float sc = ui_scale();
    bool was_open = ctx->open;
    int32_t swatch_count = s->swatches ? s->swatch_count : 0;
    int32_t preset_count = s->presets ? s->preset_count : 0;
    const char *cur_name = ui_str(s->name);
    bool same_entity = (was_open && ctx->last_kind == s->kind &&
                        ctx->last_name != NULL && strcmp(ctx->last_name, cur_name) == 0);
    bool reset_scroll = !same_entity;
    bool same_controls = (same_entity && ctx->controls_built &&
                          ctx->last_swatch_count == swatch_count &&
                          ctx->last_preset_count == preset_count &&
                          ctx->last_can_toggle == s->can_toggle &&
                          ctx->last_level_steps == s->level_steps);
    ctx->open = true;

    /* Update header in place */
    if (s->on) {
        lv_obj_set_style_bg_color(ctx->hdr_bubble, ui_color(s->accent), 0);
        lv_obj_set_style_bg_opa(ctx->hdr_bubble, 56, 0); /* 22% */
        lv_obj_set_style_text_color(ctx->hdr_icon, ui_color(s->accent), 0);
    } else {
        lv_obj_set_style_bg_color(ctx->hdr_bubble, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(ctx->hdr_bubble, UI_OPA_WELL, 0);
        lv_obj_set_style_text_color(ctx->hdr_icon, ui_color(UI_COL_MUTED), 0);
    }
    ui_set_label_text(ctx->hdr_icon, s->icon);
    ui_set_label_text(ctx->hdr_name, s->name);
    if (s->action_error && s->action_error[0] != '\0') {
        ui_set_label_text(ctx->hdr_since, s->action_error);
        lv_obj_set_style_text_color(ctx->hdr_since, ui_color(ui_error_text_color()), 0);
    } else {
        ui_set_label_text(ctx->hdr_since, s->since);
        lv_obj_set_style_text_color(ctx->hdr_since, ui_color(UI_COL_MUTED), 0);
    }

    /* Update controls in place when structural signature matches */
    if (same_controls) {
        if (ctx->big_val_lbl) {
            if (!ui_sheet_controls_is_pressing(ctx->controls) &&
                s->level_action != UI_ACTION_BUSY) {
                ui_set_label_text(ctx->big_val_lbl, s->value);
            }
            lv_obj_set_style_text_color(ctx->big_val_lbl,
                                        ui_color(s->available ? UI_COL_TEXT : UI_COL_FAINT), 0);
        }
        if (ctx->big_unit_lbl) {
            bool has_unit = (s->unit && s->unit[0] != '\0');
            if (has_unit) {
                ui_set_label_text(ctx->big_unit_lbl, s->unit);
            }
            lv_obj_set_hidden(ctx->big_unit_lbl, !has_unit);
        }
        ui_sheet_controls_update(ctx->controls, s);
    } else {
        ui_sheet_controls_stop_anims(ctx->controls);
        lv_obj_clean(ctx->controls_box);
        ui_sheet_controls_free(ctx->controls);
        ctx->controls = NULL;
        ctx->big_val_lbl = NULL;
        ctx->big_unit_lbl = NULL;

        if (s->kind != UI_SHEET_WEATHER) {
            build_big_value(ctx, s);
        }
        ctx->controls = ui_sheet_controls_build(ctx->controls_box, ctx->inner_w,
                                                ctx->big_val_lbl, s);
        lv_obj_set_hidden(ctx->controls_box, lv_obj_get_child_count(ctx->controls_box) == 0);
        ctx->controls_built = true;
        ctx->last_kind = s->kind;
        free(ctx->last_name);
        ctx->last_name = strdup(cur_name);
        ctx->last_swatch_count = swatch_count;
        ctx->last_preset_count = preset_count;
        ctx->last_can_toggle = s->can_toggle;
        ctx->last_level_steps = s->level_steps;
    }

    /* Rebuild info section only on structural change, weather, or data change */
    uint64_t info_hash = (s->kind == UI_SHEET_WEATHER) ? 0 : sheet_info_hash(s);
    bool rebuild_info = (!same_controls || !ctx->info_built ||
                         s->kind == UI_SHEET_WEATHER ||
                         info_hash != ctx->last_info_hash);
    if (rebuild_info) {
        ctx->weather_sky = NULL;
        lv_obj_clean(ctx->info_box);
        if (s->kind != UI_SHEET_WEATHER) {
            ui_sheet_build_history(ctx->info_box, ctx->inner_w, s);
        } else {
            ui_sheet_build_weather(ctx->info_box, ctx->inner_w, s, &ctx->weather_sky);
        }
        if (s->detail_count > 0) {
            ui_sheet_build_details(ctx->info_box, ctx->inner_w, s);
        }
        lv_obj_set_hidden(ctx->info_box, lv_obj_get_child_count(ctx->info_box) == 0);
        ctx->info_built = true;
        ctx->last_info_hash = info_hash;
    }

    /* Fit drawer height to body, capped at screen_h - 70px */
    lv_obj_update_layout(ctx->body);
    int32_t body_h = lv_obj_get_height(ctx->body);
    int32_t max_h = ctx->screen_h - ui_S(sc, 70.0f);
    int32_t want_h = body_h + ui_S(sc, 38.0f);
    int32_t panel_h = want_h < max_h ? want_h : max_h;
    int32_t top_inset = ui_S(sc, 14.0f);
    lv_obj_set_height(ctx->panel, panel_h);
    lv_obj_set_height(ctx->scroller, panel_h > top_inset ? panel_h - top_inset : panel_h);
    ui_set_scrollable(ctx->scroller, want_h > max_h);

    if (reset_scroll) {
        lv_obj_scroll_to_y(ctx->scroller, 0, LV_ANIM_OFF);
    }

    if (!was_open) {
        lv_anim_delete(ctx->panel, NULL);
        lv_anim_delete(obj, NULL);

        int32_t start_y = ui_S(sc, 48.0f);
        lv_obj_set_style_translate_y(ctx->panel, start_y, 0);
        ui_start_ease_anim(ctx->panel, panel_translate_y_exec_cb, start_y, 0, 180);

        lv_obj_set_style_bg_opa(obj, 0, 0);
        ui_start_ease_anim(obj, scrim_bg_opa_exec_cb, 0, 153, 160);
    }
}

void ui_sheet_tick_motion(lv_obj_t *obj, float motion_t) {
    (void)motion_t;
    if (!obj) {
        return;
    }
    sheet_ctx_t *ctx = (sheet_ctx_t *)lv_obj_get_user_data(obj);
    if (ctx && ctx->open && ctx->weather_sky) {
        lv_obj_invalidate(ctx->weather_sky);
    }
}
