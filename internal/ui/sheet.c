#include "ui_internal.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define MDI_CLOSE "\xF3\xB0\x85\x96" /* U+F0156 */

/* Builders implemented in sheet_parts.c */
extern void ui_sheet_build_slider(lv_obj_t *parent, int32_t width, const ui_sheet_t *s);
extern void ui_sheet_build_swatches(lv_obj_t *parent, int32_t width, const ui_sheet_t *s);
extern void ui_sheet_build_presets(lv_obj_t *parent, int32_t width, const ui_sheet_t *s);
extern void ui_sheet_build_power(lv_obj_t *parent, int32_t width, const ui_sheet_t *s);
extern void ui_sheet_build_history(lv_obj_t *parent, int32_t width, const ui_sheet_t *s);
extern void ui_sheet_build_weather(lv_obj_t *parent, int32_t width, const ui_sheet_t *s,
                                   lv_obj_t **out_sky);
extern void ui_sheet_build_details(lv_obj_t *parent, int32_t width, const ui_sheet_t *s);

typedef struct {
    bool open;
    ui_sheet_kind_t last_kind;
    char last_name[96];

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

    lv_obj_t *content_box;
    lv_obj_t *weather_sky;
} sheet_ctx_t;

static void sheet_delete_cb(lv_event_t *e) {
    free(lv_event_get_user_data(e));
}

static void sheet_close_now(sheet_ctx_t *ctx) {
    if (!ctx) {
        return;
    }
    ctx->open = false;
    ctx->weather_sky = NULL;
    if (ctx->root) {
        lv_obj_set_hidden(ctx->root, true);
    }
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

static void build_big_value(lv_obj_t *parent, int32_t width, const ui_sheet_t *s) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_t *row = lv_obj_create(parent);
    lv_obj_remove_style_all(row);
    lv_obj_set_size(row, width, LV_SIZE_CONTENT);
    lv_obj_set_layout(row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);
    lv_obj_set_style_pad_column(row, ui_S(sc, 2.0f), 0);
    ui_set_scrollable(row, false);

    lv_obj_t *val = ui_make_label(row, s->value, f->display_sb,
                                  s->available ? UI_COL_TEXT : UI_COL_FAINT);
    lv_obj_set_style_text_letter_space(val, -ui_S(sc, 1.5f), 0);

    if (s->unit && s->unit[0] != '\0') {
        lv_obj_t *u = ui_make_label(row, s->unit, f->value, UI_COL_MUTED);
        lv_obj_set_style_pad_top(u, ui_S(sc, 6.0f), 0);
    }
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
    lv_obj_set_style_bg_opa(cls_btn, UI_OPA_PRESSED, LV_STATE_PRESSED);
    lv_obj_set_clickable(cls_btn, true);
    ui_set_scrollable(cls_btn, false);
    lv_obj_add_event_cb(cls_btn, close_btn_click_cb, LV_EVENT_CLICKED, ctx);

    lv_obj_t *cls_ico = ui_make_label(cls_btn, MDI_CLOSE, f->ico_20, UI_COL_MUTED);
    lv_obj_center(cls_ico);

    /* Kind-specific content container */
    ctx->content_box = lv_obj_create(ctx->body);
    lv_obj_remove_style_all(ctx->content_box);
    lv_obj_set_size(ctx->content_box, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->content_box, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->content_box, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(ctx->content_box, ui_S(sc, 16.0f), 0);
    ui_set_scrollable(ctx->content_box, false);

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
        ctx->open = false;
        ctx->weather_sky = NULL;
        lv_obj_clean(ctx->content_box);
        lv_obj_set_hidden(obj, true);
        return;
    }

    float sc = ui_scale();
    bool reset_scroll = (!ctx->open || ctx->last_kind != s->kind ||
                         strcmp(ctx->last_name, ui_str(s->name)) != 0);
    ctx->open = true;
    ctx->last_kind = s->kind;
    snprintf(ctx->last_name, sizeof(ctx->last_name), "%s", ui_str(s->name));
    ctx->weather_sky = NULL;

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
    ui_set_label_text(ctx->hdr_since, s->since);

    /* Rebuild kind-specific sections cleanly */
    lv_obj_clean(ctx->content_box);

    if (s->kind != UI_SHEET_WEATHER) {
        build_big_value(ctx->content_box, ctx->inner_w, s);
    }
    if (s->kind == UI_SHEET_LIGHT || s->kind == UI_SHEET_FAN) {
        ui_sheet_build_slider(ctx->content_box, ctx->inner_w, s);
    }
    if (s->swatch_count > 0) {
        ui_sheet_build_swatches(ctx->content_box, ctx->inner_w, s);
    }
    if (s->preset_count > 0) {
        ui_sheet_build_presets(ctx->content_box, ctx->inner_w, s);
    }
    if (s->can_toggle) {
        ui_sheet_build_power(ctx->content_box, ctx->inner_w, s);
    }
    if (s->kind != UI_SHEET_WEATHER) {
        ui_sheet_build_history(ctx->content_box, ctx->inner_w, s);
    } else {
        ui_sheet_build_weather(ctx->content_box, ctx->inner_w, s, &ctx->weather_sky);
    }
    if (s->detail_count > 0) {
        ui_sheet_build_details(ctx->content_box, ctx->inner_w, s);
    }

    ui_set_scrollable(ctx->scroller, s->kind == UI_SHEET_WEATHER);

    /* Fit drawer height to body, capped at screen_h - 70px */
    lv_obj_update_layout(ctx->body);
    int32_t body_h = lv_obj_get_height(ctx->body);
    int32_t max_h = ctx->screen_h - ui_S(sc, 70.0f);
    int32_t want_h = body_h + ui_S(sc, 38.0f);
    int32_t panel_h = want_h < max_h ? want_h : max_h;
    int32_t top_inset = ui_S(sc, 14.0f);
    lv_obj_set_height(ctx->panel, panel_h);
    lv_obj_set_height(ctx->scroller, panel_h > top_inset ? panel_h - top_inset : panel_h);

    if (reset_scroll) {
        lv_obj_scroll_to_y(ctx->scroller, 0, LV_ANIM_OFF);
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
