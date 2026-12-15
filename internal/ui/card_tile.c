#include "ui_internal.h"

#include <math.h>
#include <stdlib.h>

typedef enum {
    TILE_MODE_HORIZ = 0,
    TILE_MODE_STACKED = 1,
    TILE_MODE_LAMP = 2,
    TILE_MODE_GRAPH = 3,
} tile_mode_t;

typedef struct {
    int page;
    int section;
    int card;
    int32_t width;
    int32_t height;
    bool enabled;
    bool vertical;
    tile_mode_t mode;

    lv_obj_t *root;
    lv_obj_t *halo;
    lv_obj_t *bubble;
    lv_obj_t *icon_lbl;
    lv_obj_t *spinner;
    lv_obj_t *name_lbl;
    lv_obj_t *val_lbl;
    lv_obj_t *unit_lbl;
    lv_obj_t *badge_lbl;
    lv_obj_t *spark;
    lv_obj_t *bar_track;
    lv_obj_t *bar_fill;
    bool bar_visible;
    int32_t bar_target_w;
} tile_ctx_t;

static void bar_w_exec_cb(void *obj, int32_t v) {
    lv_obj_set_width((lv_obj_t *)obj, v);
}

static tile_mode_t detect_mode(const ui_tile_t *t) {
    if (t->has_graph) {
        return TILE_MODE_GRAPH;
    }
    if (t->lamp) {
        return TILE_MODE_LAMP;
    }
    return t->vertical ? TILE_MODE_STACKED : TILE_MODE_HORIZ;
}

static int32_t tile_height_for(float sc, const ui_tile_t *t) {
    if (t->has_graph) {
        return ui_S(sc, 100.0f);
    }
    if (t->vertical) {
        return ui_S(sc, 90.0f);
    }
    return ui_S(sc, 78.0f);
}

static void tile_delete_cb(lv_event_t *e) {
    free(lv_event_get_user_data(e));
}

static void tile_tap_cb(lv_event_t *e) {
    tile_ctx_t *ctx = (tile_ctx_t *)lv_event_get_user_data(e);
    if (ctx && ctx->enabled) {
        ui_push_tap(ctx->page, ctx->section, ctx->card);
    }
}

static void tile_hold_cb(lv_event_t *e) {
    tile_ctx_t *ctx = (tile_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        ui_push_hold(ctx->page, ctx->section, ctx->card);
    }
}

static lv_obj_t *make_nonclick_box(lv_obj_t *parent) {
    lv_obj_t *box = lv_obj_create(parent);
    lv_obj_remove_style_all(box);
    lv_obj_set_clickable(box, false);
    ui_set_scrollable(box, false);
    return box;
}

static void build_level_bar(tile_ctx_t *ctx) {
    float sc = ui_scale();
    int32_t pad = ui_S(sc, 12.0f);
    int32_t bar_h = ui_S(sc, 3.0f);
    if (bar_h < 2) bar_h = 2;
    int32_t rad = (bar_h + 1) / 2;

    ctx->bar_track = make_nonclick_box(ctx->root);
    lv_obj_set_pos(ctx->bar_track, pad, ctx->height - ui_S(sc, 8.0f));
    lv_obj_set_size(ctx->bar_track, ctx->width - 2 * pad, bar_h);
    lv_obj_set_style_radius(ctx->bar_track, rad, 0);
    lv_obj_set_style_bg_color(ctx->bar_track, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(ctx->bar_track, UI_OPA_LINE, 0);

    ctx->bar_fill = make_nonclick_box(ctx->bar_track);
    lv_obj_set_pos(ctx->bar_fill, 0, 0);
    lv_obj_set_size(ctx->bar_fill, 0, bar_h);
    lv_obj_set_style_radius(ctx->bar_fill, rad, 0);
    lv_obj_set_style_bg_opa(ctx->bar_fill, LV_OPA_COVER, 0);
}

static void build_name_value(tile_ctx_t *ctx, lv_obj_t *parent, int32_t w) {
    const ui_fonts_t *f = ui_fonts();
    ctx->name_lbl = ui_make_label(parent, "", f->body_sb, UI_COL_TEXT);
    lv_obj_set_width(ctx->name_lbl, w);
    lv_label_set_long_mode(ctx->name_lbl, LV_LABEL_LONG_MODE_DOTS);

    ctx->val_lbl = ui_make_label(parent, "", f->label, UI_COL_MUTED);
    lv_obj_set_width(ctx->val_lbl, w);
    lv_label_set_long_mode(ctx->val_lbl, LV_LABEL_LONG_MODE_DOTS);
}

static void build_children(tile_ctx_t *ctx, const ui_tile_t *t) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t w = ctx->width;
    int32_t h = tile_height_for(sc, t);
    ctx->height = h;
    ctx->mode = detect_mode(t);
    ctx->vertical = t->vertical;
    lv_obj_set_height(ctx->root, h);

    int32_t stroke = ui_S(sc, 2.5f);
    if (stroke < 2) stroke = 2;

    ctx->halo = NULL;
    ctx->bubble = NULL;
    ctx->icon_lbl = NULL;
    ctx->spinner = NULL;
    ctx->name_lbl = NULL;
    ctx->val_lbl = NULL;
    ctx->unit_lbl = NULL;
    ctx->badge_lbl = NULL;
    ctx->spark = NULL;
    ctx->bar_track = NULL;
    ctx->bar_fill = NULL;
    ctx->bar_visible = false;
    ctx->bar_target_w = 0;

    if (ctx->mode == TILE_MODE_LAMP) {
        int32_t bulb_sz = ui_S(sc, 34.0f);
        int32_t bulb_x = ui_S(sc, 12.0f);
        int32_t bulb_y = t->vertical ? ui_S(sc, 11.0f)
                                     : (h - ui_S(sc, 14.0f) - bulb_sz) / 2 + ui_S(sc, 7.0f);

        int32_t halo_sz = ui_S(sc, 62.0f);
        ctx->halo = make_nonclick_box(ctx->root);
        lv_obj_set_pos(ctx->halo, bulb_x - ui_S(sc, 14.0f), bulb_y - ui_S(sc, 14.0f));
        lv_obj_set_size(ctx->halo, halo_sz, halo_sz);
        ui_attach_tile_glow(ctx->halo);

        lv_obj_t *bulb_box = make_nonclick_box(ctx->root);
        lv_obj_set_pos(bulb_box, bulb_x, bulb_y);
        lv_obj_set_size(bulb_box, bulb_sz, bulb_sz);
        ctx->icon_lbl = ui_make_label(bulb_box, "", ui_font_icon(32.0f), UI_COL_MUTED);
        lv_obj_center(ctx->icon_lbl);
        ctx->spinner = ui_spinner_create(bulb_box, ui_S(sc, 26.0f), stroke);
        lv_obj_center(ctx->spinner);

        int32_t tx = t->vertical ? ui_S(sc, 12.0f) : ui_S(sc, 58.0f);
        int32_t tw = w - tx - ui_S(sc, 12.0f);
        if (tw < 10) tw = 10;
        lv_obj_t *nv = make_nonclick_box(ctx->root);
        lv_obj_set_pos(nv, tx, 0);
        lv_obj_set_size(nv, tw, h);
        lv_obj_set_style_pad_bottom(nv, ui_S(sc, 14.0f), 0);
        lv_obj_set_style_pad_row(nv, ui_S(sc, 1.0f), 0);
        lv_obj_set_layout(nv, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(nv, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_flex_align(nv, t->vertical ? LV_FLEX_ALIGN_END : LV_FLEX_ALIGN_CENTER,
                              LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);
        build_name_value(ctx, nv, tw);
        build_level_bar(ctx);
        return;
    }

    if (ctx->mode == TILE_MODE_GRAPH) {
        int32_t sx = ui_S(sc, 12.0f);
        int32_t sw = w - 2 * sx;
        int32_t sy = ui_S(sc, 64.0f);
        int32_t sh = h - sy - ui_S(sc, 10.0f);
        if (sh < ui_S(sc, 14.0f)) sh = ui_S(sc, 14.0f);

        ctx->spark = make_nonclick_box(ctx->root);
        lv_obj_set_pos(ctx->spark, sx, sy);
        lv_obj_set_size(ctx->spark, sw, sh);
        ui_curve_style_t cs = {
            .stroke_a = t->accent,
            .stroke_b = t->accent,
            .fill_col = t->accent,
            .fill_opa = 97,
            .stroke_width_logical = 1.8f,
            .draw_now_dot = false,
        };
        ui_attach_curve(ctx->spark, &cs);

        int32_t pad_x = ui_S(sc, 10.0f);
        int32_t inner_w = w - 2 * pad_x;
        lv_obj_t *col = make_nonclick_box(ctx->root);
        lv_obj_set_pos(col, pad_x, ui_S(sc, 11.0f));
        lv_obj_set_size(col, inner_w, LV_SIZE_CONTENT);
        lv_obj_set_layout(col, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(col, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_style_pad_row(col, ui_S(sc, 2.0f), 0);

        lv_obj_t *top = make_nonclick_box(col);
        lv_obj_set_size(top, inner_w, LV_SIZE_CONTENT);
        lv_obj_set_layout(top, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(top, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(top, LV_FLEX_ALIGN_SPACE_BETWEEN, LV_FLEX_ALIGN_CENTER,
                              LV_FLEX_ALIGN_CENTER);
        lv_obj_set_style_pad_column(top, ui_S(sc, 5.0f), 0);

        ctx->name_lbl = ui_make_label(top, "", ui_font_inter(13.5f, 500), UI_COL_MUTED);
        lv_obj_set_flex_grow(ctx->name_lbl, 1);
        lv_label_set_long_mode(ctx->name_lbl, LV_LABEL_LONG_MODE_DOTS);

        ctx->badge_lbl = ui_make_label(top, "", f->label_sb, UI_COL_MUTED);

        lv_obj_t *vrow = make_nonclick_box(col);
        lv_obj_set_size(vrow, inner_w, LV_SIZE_CONTENT);
        lv_obj_set_layout(vrow, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(vrow, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(vrow, LV_FLEX_ALIGN_SPACE_BETWEEN, LV_FLEX_ALIGN_CENTER,
                              LV_FLEX_ALIGN_CENTER);
        lv_obj_set_style_pad_column(vrow, ui_S(sc, 3.0f), 0);

        lv_obj_t *vleft = make_nonclick_box(vrow);
        lv_obj_set_size(vleft, LV_SIZE_CONTENT, LV_SIZE_CONTENT);
        lv_obj_set_flex_grow(vleft, 1);
        lv_obj_set_layout(vleft, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(vleft, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(vleft, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_END, LV_FLEX_ALIGN_END);

        ctx->val_lbl = ui_make_label(vleft, "", f->large_sb, UI_COL_TEXT);
        lv_obj_set_style_text_letter_space(ctx->val_lbl, -ui_S(sc, 0.5f), 0);

        ctx->unit_lbl = ui_make_label(vleft, "", ui_font_inter(13.5f, 500), UI_COL_MUTED);
        lv_obj_set_style_pad_bottom(ctx->unit_lbl, ui_S(sc, 3.0f), 0);

        int32_t ico_box_sz = ui_S(sc, 20.0f);
        lv_obj_t *ico_box = make_nonclick_box(vrow);
        lv_obj_set_size(ico_box, ico_box_sz, ico_box_sz);
        ctx->icon_lbl = ui_make_label(ico_box, "", f->ico_16, t->accent);
        lv_obj_center(ctx->icon_lbl);
        ctx->spinner = ui_spinner_create(ico_box, ui_S(sc, 18.0f), stroke);
        lv_obj_center(ctx->spinner);
        return;
    }

    if (ctx->mode == TILE_MODE_STACKED) {
        int32_t pad = ui_S(sc, 12.0f);
        int32_t bsz = ui_S(sc, 30.0f);
        ctx->bubble = make_nonclick_box(ctx->root);
        lv_obj_set_pos(ctx->bubble, pad, ui_S(sc, 11.0f));
        lv_obj_set_size(ctx->bubble, bsz, bsz);
        lv_obj_set_style_radius(ctx->bubble, bsz / 2, 0);
        ctx->icon_lbl = ui_make_label(ctx->bubble, "", f->ico_17, UI_COL_MUTED);
        lv_obj_center(ctx->icon_lbl);
        ctx->spinner = ui_spinner_create(ctx->bubble, ui_S(sc, 18.0f), stroke);
        lv_obj_center(ctx->spinner);

        int32_t tw = w - 2 * pad;
        lv_obj_t *nv = make_nonclick_box(ctx->root);
        lv_obj_set_pos(nv, pad, 0);
        lv_obj_set_size(nv, tw, h);
        lv_obj_set_style_pad_bottom(nv, ui_S(sc, 14.0f), 0);
        lv_obj_set_style_pad_row(nv, ui_S(sc, 1.0f), 0);
        lv_obj_set_layout(nv, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(nv, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_flex_align(nv, LV_FLEX_ALIGN_END, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);
        build_name_value(ctx, nv, tw);
        build_level_bar(ctx);
        return;
    }

    /* Default horizontal tile */
    int32_t pad = ui_S(sc, 12.0f);
    int32_t bsz = ui_S(sc, 38.0f);
    ctx->bubble = make_nonclick_box(ctx->root);
    lv_obj_set_pos(ctx->bubble, pad, (h - ui_S(sc, 4.0f) - bsz) / 2);
    lv_obj_set_size(ctx->bubble, bsz, bsz);
    lv_obj_set_style_radius(ctx->bubble, bsz / 2, 0);
    ctx->icon_lbl = ui_make_label(ctx->bubble, "", f->ico_20, UI_COL_MUTED);
    lv_obj_center(ctx->icon_lbl);
    ctx->spinner = ui_spinner_create(ctx->bubble, ui_S(sc, 22.0f), stroke);
    lv_obj_center(ctx->spinner);

    int32_t tx = pad + bsz + ui_S(sc, 11.0f);
    int32_t tw = w - tx - pad;
    if (tw < 10) tw = 10;
    lv_obj_t *nv = make_nonclick_box(ctx->root);
    lv_obj_set_pos(nv, tx, 0);
    lv_obj_set_size(nv, tw, h);
    lv_obj_set_style_pad_bottom(nv, ui_S(sc, 4.0f), 0);
    lv_obj_set_style_pad_row(nv, ui_S(sc, 1.0f), 0);
    lv_obj_set_layout(nv, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(nv, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_flex_align(nv, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);
    build_name_value(ctx, nv, tw);
    build_level_bar(ctx);
}

static void apply_tile(tile_ctx_t *ctx, const ui_tile_t *t) {
    bool lit = t->on && t->available;
    const char *err_msg = (t->action_msg && t->action_msg[0] != '\0') ? t->action_msg : "Failed";
    ctx->enabled = t->tappable && t->available;
    if (t->card >= 0) {
        ctx->card = t->card;
    }

    ui_action_apply_card_border(ctx->root, t->action,
                                UI_COL_BRIGHT, UI_OPA_CARD,
                                UI_COL_BRIGHT, UI_OPA_BORDER);
    ui_tile_glow_update(ctx->root, lit, t->accent, 77, false, 0.0f, 0.0f, 0.0f, UI_RADIUS_LOGICAL);

    if (ctx->mode == TILE_MODE_GRAPH) {
        ui_set_label_text(ctx->name_lbl, t->name);
        ui_set_label_text(ctx->val_lbl, t->value);
        lv_obj_set_style_text_color(ctx->val_lbl,
                                    ui_color(t->available ? UI_COL_TEXT : UI_COL_FAINT), 0);
        ui_set_label_text(ctx->unit_lbl, t->unit);

        if (t->action == UI_ACTION_ERROR) {
            ui_spinner_set_active(ctx->spinner, false, UI_COL_TEXT);
            lv_obj_set_hidden(ctx->icon_lbl, false);
            ui_set_label_text(ctx->icon_lbl, UI_MDI_ERROR);
            lv_obj_set_style_text_color(ctx->icon_lbl, ui_color(UI_COL_BAD), 0);
            lv_obj_set_hidden(ctx->badge_lbl, false);
            ui_set_label_text(ctx->badge_lbl, err_msg);
            lv_obj_set_style_text_color(ctx->badge_lbl, ui_color(ui_error_text_color()), 0);
        } else {
            bool has_badge = t->badge && t->badge[0] != '\0';
            lv_obj_set_hidden(ctx->badge_lbl, !has_badge);
            if (has_badge) {
                ui_set_label_text(ctx->badge_lbl, t->badge);
                lv_obj_set_style_text_color(ctx->badge_lbl, ui_color(t->badge_color), 0);
            }
            ui_set_label_text(ctx->icon_lbl, t->icon);
            lv_obj_set_style_text_color(ctx->icon_lbl, ui_color(t->accent), 0);
            if (t->action == UI_ACTION_BUSY) {
                lv_obj_set_hidden(ctx->icon_lbl, true);
                ui_spinner_set_active(ctx->spinner, true, lit ? t->accent : UI_COL_TEXT);
            } else {
                ui_spinner_set_active(ctx->spinner, false, UI_COL_TEXT);
                lv_obj_set_hidden(ctx->icon_lbl, false);
            }
        }

        ui_curve_style_t cs = {
            .stroke_a = t->accent,
            .stroke_b = t->accent,
            .fill_col = t->accent,
            .fill_opa = 97,
            .stroke_width_logical = 1.8f,
            .draw_now_dot = false,
        };
        ui_curve_update(ctx->spark, &t->graph, &cs);
        return;
    }

    ui_set_label_text(ctx->name_lbl, t->name);
    lv_obj_set_style_text_color(ctx->name_lbl,
                                ui_color(t->available ? UI_COL_TEXT : UI_COL_FAINT), 0);

    if (t->action == UI_ACTION_ERROR) {
        ui_spinner_set_active(ctx->spinner, false, UI_COL_TEXT);
        lv_obj_set_hidden(ctx->icon_lbl, false);
        ui_set_label_text(ctx->icon_lbl, UI_MDI_ERROR);
        lv_obj_set_style_text_color(ctx->icon_lbl, ui_color(UI_COL_BAD), 0);
        ui_set_label_text(ctx->val_lbl, err_msg);
        lv_obj_set_style_text_color(ctx->val_lbl, ui_color(ui_error_text_color()), 0);
        if (ctx->mode == TILE_MODE_LAMP) {
            ui_tile_glow_update(ctx->halo, true, UI_COL_BAD, 70, true, 0.5f, 0.5f, 0.45f, 31.0f);
        } else if (ctx->bubble) {
            lv_obj_set_style_bg_color(ctx->bubble, ui_color(UI_COL_BAD), 0);
            lv_obj_set_style_bg_opa(ctx->bubble, 0x38, 0);
        }
    } else {
        ui_set_label_text(ctx->val_lbl, t->value);
        ui_rgb_t val_col = lit ? ui_mix_rgb(t->accent, UI_COL_BRIGHT, 0.45f) : UI_COL_MUTED;
        lv_obj_set_style_text_color(ctx->val_lbl, ui_color(val_col), 0);

        ui_set_label_text(ctx->icon_lbl, t->icon);
        if (ctx->mode == TILE_MODE_LAMP) {
            ui_rgb_t ico_col = !t->available ? UI_COL_FAINT : (lit ? t->accent : UI_COL_MUTED);
            lv_obj_set_style_text_color(ctx->icon_lbl, ui_color(ico_col), 0);
            ui_tile_glow_update(ctx->halo, lit, t->accent, 115, true, 0.5f, 0.5f, 0.45f, 31.0f);
        } else if (ctx->bubble) {
            lv_obj_set_style_bg_color(ctx->bubble, ui_color(lit ? t->accent : UI_COL_BRIGHT), 0);
            lv_obj_set_style_bg_opa(ctx->bubble, lit ? 56 : UI_OPA_WELL, 0);
            lv_obj_set_style_text_color(ctx->icon_lbl, ui_color(lit ? t->accent : UI_COL_MUTED), 0);
        }

        if (t->action == UI_ACTION_BUSY) {
            lv_obj_set_hidden(ctx->icon_lbl, true);
            ui_spinner_set_active(ctx->spinner, true, lit ? t->accent : UI_COL_TEXT);
        } else {
            ui_spinner_set_active(ctx->spinner, false, UI_COL_TEXT);
            lv_obj_set_hidden(ctx->icon_lbl, false);
        }
    }

    if (ctx->bar_track && ctx->bar_fill) {
        bool show_bar = lit && t->level >= 0.0f;
        if (show_bar) {
            float lvl = t->level;
            if (lvl < 0.0f) lvl = 0.0f;
            if (lvl > 1.0f) lvl = 1.0f;
            int32_t track_w = ctx->width - 2 * ui_S(ui_scale(), 12.0f);
            int32_t target_w = (int32_t)lroundf((float)track_w * lvl);
            lv_obj_set_hidden(ctx->bar_track, false);
            lv_obj_set_style_bg_color(ctx->bar_fill, ui_color(t->accent), 0);
            if (ctx->bar_visible) {
                if (target_w != ctx->bar_target_w) {
                    int32_t cur_w = lv_obj_get_style_width(ctx->bar_fill, LV_PART_MAIN);
                    lv_anim_delete(ctx->bar_fill, bar_w_exec_cb);
                    if (cur_w != target_w) {
                        ui_start_ease_anim(ctx->bar_fill, bar_w_exec_cb, cur_w, target_w, 160);
                    }
                    ctx->bar_target_w = target_w;
                }
            } else {
                lv_anim_delete(ctx->bar_fill, bar_w_exec_cb);
                lv_obj_set_width(ctx->bar_fill, target_w);
                ctx->bar_target_w = target_w;
            }
        } else {
            lv_anim_delete(ctx->bar_fill, bar_w_exec_cb);
            lv_obj_set_hidden(ctx->bar_track, true);
            ctx->bar_target_w = 0;
        }
        ctx->bar_visible = show_bar;
    }
}

lv_obj_t *ui_card_tile_create(lv_obj_t *parent, int page, int section, int card,
                              int32_t width, const ui_tile_t *t) {
    float sc = ui_scale();
    int32_t h = t ? tile_height_for(sc, t) : ui_S(sc, 78.0f);
    lv_obj_t *obj = ui_make_card(parent, width, h);
    ui_set_press_feedback(obj);
    ui_attach_tile_glow(obj);

    tile_ctx_t *ctx = (tile_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->page = page;
    ctx->section = section;
    ctx->card = card;
    ctx->width = width;
    ctx->height = h;
    ctx->root = obj;

    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, tile_tap_cb, LV_EVENT_SHORT_CLICKED, ctx);
    lv_obj_add_event_cb(obj, tile_hold_cb, LV_EVENT_LONG_PRESSED, ctx);
    lv_obj_add_event_cb(obj, tile_delete_cb, LV_EVENT_DELETE, ctx);

    if (t) {
        build_children(ctx, t);
        apply_tile(ctx, t);
    }
    return obj;
}

void ui_card_tile_update(lv_obj_t *obj, const ui_tile_t *t) {
    if (!obj || !t) {
        return;
    }
    tile_ctx_t *ctx = (tile_ctx_t *)lv_obj_get_user_data(obj);
    if (!ctx) {
        return;
    }
    tile_mode_t want = detect_mode(t);
    if (want != ctx->mode || (want == TILE_MODE_LAMP && t->vertical != ctx->vertical)) {
        lv_obj_clean(obj);
        build_children(ctx, t);
    }
    apply_tile(ctx, t);
}
