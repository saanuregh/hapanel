#include "ui_internal.h"

#include <math.h>
#include <stdlib.h>

typedef struct {
    int page;
    int section;
    int card;
    bool enabled;
    bool can_hold;
} press_target_t;

typedef struct {
    press_target_t target;
    lv_obj_t *root;
    lv_obj_t *name_lbl;
    lv_obj_t *badge_lbl;
    lv_obj_t *val_lbl;
    lv_obj_t *unit_lbl;
    lv_obj_t *spark;
    lv_obj_t *spinner;
} stat_slot_t;

typedef struct {
    press_target_t target;
    lv_obj_t *root;
    lv_obj_t *name_lbl;
    lv_obj_t *val_lbl;
    lv_obj_t *spinner;
} toggle_slot_t;

typedef struct {
    int page;
    int section;
    int32_t width;
    lv_obj_t *root;

    press_target_t header_target;
    lv_obj_t *header_row;
    lv_obj_t *header_bubble;
    lv_obj_t *header_icon;
    lv_obj_t *header_spinner;
    lv_obj_t *title_lbl;
    lv_obj_t *state_lbl;
    lv_obj_t *headline_box;
    lv_obj_t *headline_val;
    lv_obj_t *headline_unit;

    press_target_t headline_target;
    lv_obj_t *headline_row;
    lv_obj_t *headline_spark;
    lv_obj_t *headline_spinner;

    lv_obj_t *stats_box;
    stat_slot_t *stats;
    int32_t stat_count;
    bool stat_graphs;

    lv_obj_t *toggles_box;
    toggle_slot_t *toggles;
    int32_t toggle_count;
} group_ctx_t;

static void press_tap_cb(lv_event_t *e) {
    press_target_t *t = (press_target_t *)lv_event_get_user_data(e);
    if (t && t->enabled) {
        ui_push_tap(t->page, t->section, t->card);
    }
}

static void press_hold_cb(lv_event_t *e) {
    press_target_t *t = (press_target_t *)lv_event_get_user_data(e);
    if (t && t->can_hold) {
        ui_push_hold(t->page, t->section, t->card);
    }
}

static void group_delete_cb(lv_event_t *e) {
    group_ctx_t *ctx = (group_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    free(ctx->stats);
    free(ctx->toggles);
    free(ctx);
}

static lv_obj_t *make_box(lv_obj_t *parent, bool clickable) {
    lv_obj_t *box = lv_obj_create(parent);
    lv_obj_remove_style_all(box);
    if (!clickable) {
        lv_obj_set_clickable(box, false);
    }
    ui_set_scrollable(box, false);
    return box;
}

static void rebuild_stats(group_ctx_t *ctx, int32_t count, bool graphs) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_clean(ctx->stats_box);
    free(ctx->stats);
    ctx->stats = NULL;
    ctx->stat_count = count;
    ctx->stat_graphs = graphs;

    if (count <= 0) {
        lv_obj_set_hidden(ctx->stats_box, true);
        return;
    }
    lv_obj_set_hidden(ctx->stats_box, false);

    int32_t cols = count < 4 ? count : 4;
    int32_t cell_pad = ui_S(sc, 4.0f);
    int32_t outer_pad = ui_S(sc, 12.0f);
    int32_t pad_x = outer_pad - cell_pad;
    int32_t orig_gap = graphs ? ui_S(sc, 10.0f) : 0;
    int32_t col_stride = (ctx->width - 2 * outer_pad + orig_gap) / cols;
    int32_t box_gap = graphs ? (orig_gap - 2 * cell_pad) : 0;
    if (box_gap < 0) box_gap = 0;
    int32_t item_w = col_stride - box_gap;
    int32_t inner_w = item_w - 2 * cell_pad;
    if (inner_w < 8) inner_w = 8;
    int32_t item_h = ui_S(sc, graphs ? 84.0f : 48.0f);
    int32_t rows = (count + cols - 1) / cols;

    lv_obj_set_size(ctx->stats_box, ctx->width, rows * item_h + ui_S(sc, 4.0f));
    ctx->stats = (stat_slot_t *)calloc((size_t)count, sizeof(stat_slot_t));
    if (!ctx->stats) {
        ctx->stat_count = 0;
        return;
    }

    for (int32_t i = 0; i < count; i++) {
        stat_slot_t *s = &ctx->stats[i];
        s->target.page = ctx->page;
        s->target.section = ctx->section;
        s->target.can_hold = true;

        s->root = make_box(ctx->stats_box, true);
        lv_obj_set_pos(s->root, pad_x + (i % cols) * col_stride,
                       ui_S(sc, 2.0f) + (i / cols) * item_h);
        lv_obj_set_size(s->root, item_w, item_h);
        lv_obj_set_layout(s->root, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(s->root, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_flex_align(s->root, graphs ? LV_FLEX_ALIGN_START : LV_FLEX_ALIGN_CENTER,
                              LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);
        lv_obj_set_style_pad_hor(s->root, cell_pad, 0);
        lv_obj_set_style_pad_row(s->root, ui_S(sc, 1.0f), 0);
        lv_obj_set_style_radius(s->root, ui_S(sc, 10.0f), 0);
        ui_set_press_feedback(s->root);
        lv_obj_add_event_cb(s->root, press_tap_cb, LV_EVENT_SHORT_CLICKED, &s->target);
        lv_obj_add_event_cb(s->root, press_hold_cb, LV_EVENT_LONG_PRESSED, &s->target);

        lv_obj_t *top = make_box(s->root, false);
        lv_obj_set_size(top, inner_w, LV_SIZE_CONTENT);
        lv_obj_set_layout(top, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(top, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(top, LV_FLEX_ALIGN_SPACE_BETWEEN, LV_FLEX_ALIGN_CENTER,
                              LV_FLEX_ALIGN_CENTER);
        lv_obj_set_style_pad_column(top, ui_S(sc, 4.0f), 0);

        s->name_lbl = ui_make_label(top, "", f->caption, UI_COL_MUTED);
        lv_obj_set_flex_grow(s->name_lbl, 1);
        lv_label_set_long_mode(s->name_lbl, LV_LABEL_LONG_MODE_DOTS);

        s->badge_lbl = ui_make_label(top, "", f->caption_sb, UI_COL_MUTED);

        lv_obj_t *vrow = make_box(s->root, false);
        lv_obj_set_size(vrow, inner_w, LV_SIZE_CONTENT);
        lv_obj_set_layout(vrow, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(vrow, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(vrow, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_END, LV_FLEX_ALIGN_END);

        s->val_lbl = ui_make_label(vrow, "", f->value_sb, UI_COL_TEXT);
        s->unit_lbl = ui_make_label(vrow, "", f->caption, UI_COL_MUTED);
        lv_obj_set_style_pad_bottom(s->unit_lbl, ui_S(sc, 1.0f), 0);

        if (graphs) {
            s->spark = make_box(s->root, false);
            lv_obj_set_size(s->spark, inner_w, ui_S(sc, 30.0f));
            ui_curve_style_t cs = {
                .stroke_a = UI_COL_MUTED,
                .stroke_b = UI_COL_MUTED,
                .fill_col = UI_COL_MUTED,
                .fill_opa = 97,
                .stroke_width_logical = 1.8f,
                .draw_now_dot = false,
            };
            ui_attach_curve(s->spark, &cs);
        }

        s->spinner = ui_spinner_create(s->root, ui_S(sc, 14.0f), 2);
        lv_obj_set_ignore_layout(s->spinner, true);
        lv_obj_align(s->spinner, LV_ALIGN_TOP_RIGHT, -ui_S(sc, 4.0f), ui_S(sc, 4.0f));
    }
}

static void rebuild_toggles(group_ctx_t *ctx, int32_t count) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_clean(ctx->toggles_box);
    free(ctx->toggles);
    ctx->toggles = NULL;
    ctx->toggle_count = count;

    if (count <= 0) {
        lv_obj_set_hidden(ctx->toggles_box, true);
        return;
    }
    lv_obj_set_hidden(ctx->toggles_box, false);

    int32_t pad_x = ui_S(sc, 10.0f);
    int32_t gap = ui_S(sc, 6.0f);
    int32_t chip_w = (ctx->width - 2 * pad_x - 3 * gap) / 4;
    int32_t chip_h = ui_S(sc, 44.0f);
    int32_t row_h = ui_S(sc, 50.0f);
    int32_t rows = (count + 3) / 4;

    lv_obj_set_size(ctx->toggles_box, ctx->width, rows * row_h + ui_S(sc, 4.0f));
    ctx->toggles = (toggle_slot_t *)calloc((size_t)count, sizeof(toggle_slot_t));
    if (!ctx->toggles) {
        ctx->toggle_count = 0;
        return;
    }

    for (int32_t i = 0; i < count; i++) {
        toggle_slot_t *tg = &ctx->toggles[i];
        tg->target.page = ctx->page;
        tg->target.section = ctx->section;
        tg->target.can_hold = true;

        tg->root = make_box(ctx->toggles_box, true);
        lv_obj_set_pos(tg->root, pad_x + (i % 4) * (chip_w + gap),
                       ui_S(sc, 4.0f) + (i / 4) * row_h);
        lv_obj_set_size(tg->root, chip_w, chip_h);
        lv_obj_set_style_radius(tg->root, ui_S(sc, 12.0f), 0);
        lv_obj_set_style_bg_color(tg->root, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(tg->root, UI_OPA_GRID, 0);
        ui_set_press_feedback(tg->root);
        lv_obj_set_style_pad_left(tg->root, ui_S(sc, 9.0f), 0);
        lv_obj_set_style_pad_right(tg->root, ui_S(sc, 6.0f), 0);
        lv_obj_set_layout(tg->root, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(tg->root, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_flex_align(tg->root, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_START,
                              LV_FLEX_ALIGN_START);
        ui_attach_tile_glow(tg->root);
        lv_obj_add_event_cb(tg->root, press_tap_cb, LV_EVENT_SHORT_CLICKED, &tg->target);
        lv_obj_add_event_cb(tg->root, press_hold_cb, LV_EVENT_LONG_PRESSED, &tg->target);

        int32_t tw = chip_w - ui_S(sc, 15.0f);
        if (tw < 8) tw = 8;
        tg->name_lbl = ui_make_label(tg->root, "", f->label_sb, UI_COL_TEXT);
        lv_obj_set_width(tg->name_lbl, tw);
        lv_label_set_long_mode(tg->name_lbl, LV_LABEL_LONG_MODE_DOTS);

        tg->val_lbl = ui_make_label(tg->root, "", f->caption, UI_COL_MUTED);
        lv_obj_set_width(tg->val_lbl, tw);
        lv_label_set_long_mode(tg->val_lbl, LV_LABEL_LONG_MODE_DOTS);

        tg->spinner = ui_spinner_create(tg->root, ui_S(sc, 15.0f), 2);
        lv_obj_set_ignore_layout(tg->spinner, true);
        lv_obj_align(tg->spinner, LV_ALIGN_RIGHT_MID, -ui_S(sc, 6.0f), 0);
    }
}

static void apply_group(group_ctx_t *ctx, const ui_group_t *g) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t bw = ui_hairline_w(sc);

    bool lit = g->has_header && g->header.on && g->header.available;
    ui_rgb_t accent = g->has_header ? g->header.accent : UI_COL_MUTED;
    const char *glyph = g->has_header ? g->header.icon : g->headline.icon;
    ui_action_state_t hact = g->has_header ? g->header.action : UI_ACTION_NONE;
    const char *herr = (g->header.action_msg && g->header.action_msg[0] != '\0')
                           ? g->header.action_msg
                           : "Failed";

    ctx->header_target.card = g->header.card;
    ctx->header_target.enabled = g->has_header && g->header.tappable && g->header.available;
    ctx->header_target.can_hold = g->has_header;
    lv_obj_set_clickable(ctx->header_row, g->has_header);

    ui_set_label_text(ctx->title_lbl, g->title);
    bool has_state = g->has_header && g->header.value && g->header.value[0] != '\0';
    lv_obj_set_hidden(ctx->state_lbl, !has_state);

    ui_action_apply_card_border(ctx->header_row, hact,
                                UI_COL_BRIGHT, LV_OPA_TRANSP,
                                UI_COL_BRIGHT, LV_OPA_TRANSP);
    lv_obj_set_style_border_width(ctx->header_row, hact == UI_ACTION_NONE ? 0 : bw, 0);
    ui_spinner_set_active(ctx->header_spinner, hact == UI_ACTION_BUSY,
                          lit ? accent : UI_COL_TEXT);

    if (hact == UI_ACTION_ERROR) {
        lv_obj_set_hidden(ctx->header_icon, false);
        lv_obj_set_style_bg_color(ctx->header_bubble, ui_color(UI_COL_BAD), 0);
        lv_obj_set_style_bg_opa(ctx->header_bubble, 0x38, 0);
        ui_set_label_text(ctx->header_icon, UI_MDI_ERROR);
        lv_obj_set_style_text_color(ctx->header_icon, ui_color(UI_COL_BAD), 0);
        if (has_state) {
            ui_set_label_text(ctx->state_lbl, herr);
            lv_obj_set_style_text_color(ctx->state_lbl, ui_color(ui_error_text_color()), 0);
        }
    } else {
        lv_obj_set_style_bg_color(ctx->header_bubble, ui_color(lit ? accent : UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(ctx->header_bubble, lit ? 56 : UI_OPA_WELL, 0);
        if (hact == UI_ACTION_BUSY) {
            lv_obj_set_hidden(ctx->header_icon, true);
        } else {
            lv_obj_set_hidden(ctx->header_icon, false);
            ui_set_label_text(ctx->header_icon, glyph);
            lv_obj_set_style_text_color(ctx->header_icon, ui_color(lit ? accent : UI_COL_MUTED), 0);
        }
        if (has_state) {
            ui_set_label_text(ctx->state_lbl, g->header.value);
            lv_obj_set_style_text_color(ctx->state_lbl, ui_color(lit ? accent : UI_COL_MUTED), 0);
        }
    }

    lv_obj_set_hidden(ctx->headline_box, !g->has_headline);
    if (g->has_headline) {
        ui_set_label_text(ctx->headline_val, g->headline.value);
        ui_set_label_text(ctx->headline_unit, g->headline.unit);
    }

    bool show_hspark = g->has_headline && g->headline.has_graph && g->headline.graph.seg_count > 0;
    lv_obj_set_hidden(ctx->headline_row, !show_hspark);
    if (show_hspark) {
        ctx->headline_target.card = g->headline.card;
        ctx->headline_target.enabled = g->headline.tappable && g->headline.available;
        ctx->headline_target.can_hold = true;
        ui_curve_style_t cs = {
            .stroke_a = g->headline.accent,
            .stroke_b = g->headline.accent,
            .fill_col = g->headline.accent,
            .fill_opa = 97,
            .stroke_width_logical = 1.8f,
            .draw_now_dot = false,
        };
        ui_curve_update(ctx->headline_spark, &g->headline.graph, &cs);
        lv_obj_set_style_border_width(ctx->headline_row,
                                      g->headline.action != UI_ACTION_NONE ? bw : 0, 0);
        ui_action_apply_card_border(ctx->headline_row, g->headline.action,
                                    UI_COL_BRIGHT, LV_OPA_TRANSP,
                                    UI_COL_BRIGHT, LV_OPA_TRANSP);
        ui_spinner_set_active(ctx->headline_spinner,
                              g->headline.action == UI_ACTION_BUSY,
                              g->headline.accent);
    } else {
        ui_spinner_set_active(ctx->headline_spinner, false, UI_COL_TEXT);
    }

    int32_t scnt = g->stats && g->stat_count > 0 ? g->stat_count : 0;
    if (scnt != ctx->stat_count || g->stat_graphs != ctx->stat_graphs) {
        rebuild_stats(ctx, scnt, g->stat_graphs);
    }
    for (int32_t i = 0; i < ctx->stat_count; i++) {
        const ui_tile_t *st = &g->stats[i];
        stat_slot_t *s = &ctx->stats[i];
        s->target.card = st->card;
        s->target.enabled = st->tappable && st->available;

        ui_set_label_text(s->name_lbl, st->name);
        if (st->action == UI_ACTION_BUSY) {
            lv_obj_set_hidden(s->badge_lbl, true);
            ui_spinner_set_active(s->spinner, true,
                                  (st->on && st->available) ? st->accent : UI_COL_TEXT);
            lv_obj_set_style_border_width(s->root, 0, 0);
        } else if (st->action == UI_ACTION_ERROR) {
            ui_spinner_set_active(s->spinner, false, UI_COL_TEXT);
            lv_obj_set_style_border_width(s->root, bw, 0);
            lv_obj_set_style_border_color(s->root, ui_color(UI_COL_BAD), 0);
            lv_obj_set_style_border_opa(s->root, UI_OPA_ERR_BDR, 0);
            lv_obj_set_style_text_font(s->badge_lbl, f->ico_15, 0);
            ui_set_label_text(s->badge_lbl, UI_MDI_ERROR);
            lv_obj_set_style_text_color(s->badge_lbl, ui_color(UI_COL_BAD), 0);
            lv_obj_set_hidden(s->badge_lbl, false);
        } else {
            ui_spinner_set_active(s->spinner, false, UI_COL_TEXT);
            lv_obj_set_style_border_width(s->root, 0, 0);
            bool has_badge = st->badge && st->badge[0] != '\0';
            lv_obj_set_hidden(s->badge_lbl, !has_badge);
            if (has_badge) {
                lv_obj_set_style_text_font(s->badge_lbl, f->caption_sb, 0);
                ui_set_label_text(s->badge_lbl, st->badge);
                lv_obj_set_style_text_color(s->badge_lbl, ui_color(st->badge_color), 0);
            }
        }
        ui_set_label_text(s->val_lbl, st->value);
        lv_obj_set_style_text_color(s->val_lbl,
                                    ui_color(st->available ? UI_COL_TEXT : UI_COL_FAINT), 0);
        ui_set_label_text(s->unit_lbl, st->unit);
        if (s->spark) {
            ui_curve_style_t cs = {
                .stroke_a = st->accent,
                .stroke_b = st->accent,
                .fill_col = st->accent,
                .fill_opa = 97,
                .stroke_width_logical = 1.8f,
                .draw_now_dot = false,
            };
            ui_curve_update(s->spark, st->has_graph ? &st->graph : NULL, &cs);
        }
    }

    int32_t tcnt = g->toggles && g->toggle_count > 0 ? g->toggle_count : 0;
    if (tcnt != ctx->toggle_count) {
        rebuild_toggles(ctx, tcnt);
    }
    for (int32_t i = 0; i < ctx->toggle_count; i++) {
        const ui_tile_t *tt = &g->toggles[i];
        toggle_slot_t *tg = &ctx->toggles[i];
        bool tlit = tt->on && tt->available;
        const char *terr = (tt->action_msg && tt->action_msg[0] != '\0') ? tt->action_msg : "Failed";
        tg->target.card = tt->card;
        tg->target.enabled = tt->tappable && tt->available;

        ui_tile_glow_update(tg->root, tlit, tt->accent, 77, false, 0.0f, 0.0f, 0.0f, 12.0f);
        ui_set_label_text(tg->name_lbl, tt->name);
        ui_action_apply_card_border(tg->root, tt->action,
                                    UI_COL_BRIGHT, UI_OPA_GRID,
                                    UI_COL_BRIGHT, LV_OPA_TRANSP);
        lv_obj_set_style_border_width(tg->root, tt->action == UI_ACTION_NONE ? 0 : bw, 0);
        ui_spinner_set_active(tg->spinner, tt->action == UI_ACTION_BUSY,
                              tlit ? tt->accent : UI_COL_TEXT);
        if (tt->action == UI_ACTION_ERROR) {
            ui_set_label_text(tg->val_lbl, terr);
            lv_obj_set_style_text_color(tg->val_lbl, ui_color(ui_error_text_color()), 0);
        } else {
            ui_set_label_text(tg->val_lbl, tt->value);
            lv_obj_set_style_text_color(tg->val_lbl, ui_color(tlit ? UI_COL_TEXT : UI_COL_MUTED), 0);
        }
    }
}

lv_obj_t *ui_card_group_create(lv_obj_t *parent, int page, int section, int card,
                               int32_t width, const ui_group_t *g) {
    (void)card;
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_t *obj = ui_make_card(parent, width, LV_SIZE_CONTENT);
    lv_obj_set_style_pad_bottom(obj, ui_S(sc, 6.0f), 0);
    lv_obj_set_layout(obj, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(obj, LV_FLEX_FLOW_COLUMN);

    group_ctx_t *ctx = (group_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->page = page;
    ctx->section = section;
    ctx->width = width;
    ctx->root = obj;
    ctx->header_target.page = page;
    ctx->header_target.section = section;
    ctx->headline_target.page = page;
    ctx->headline_target.section = section;

    lv_obj_t *hdr = make_box(obj, true);
    ctx->header_row = hdr;
    lv_obj_set_size(hdr, width, ui_S(sc, 54.0f));
    lv_obj_set_style_pad_left(hdr, ui_S(sc, 12.0f), 0);
    lv_obj_set_style_pad_right(hdr, ui_S(sc, 14.0f), 0);
    lv_obj_set_style_pad_top(hdr, ui_S(sc, 6.0f), 0);
    lv_obj_set_style_pad_column(hdr, ui_S(sc, 10.0f), 0);
    lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_radius(hdr, ui_S(sc, UI_RADIUS_LOGICAL), 0);
    ui_set_press_feedback(hdr);
    lv_obj_add_event_cb(hdr, press_tap_cb, LV_EVENT_SHORT_CLICKED, &ctx->header_target);
    lv_obj_add_event_cb(hdr, press_hold_cb, LV_EVENT_LONG_PRESSED, &ctx->header_target);

    int32_t bsz = ui_S(sc, 32.0f);
    ctx->header_bubble = make_box(hdr, false);
    lv_obj_set_size(ctx->header_bubble, bsz, bsz);
    lv_obj_set_style_radius(ctx->header_bubble, bsz / 2, 0);
    ctx->header_icon = ui_make_label(ctx->header_bubble, "", f->ico_17, UI_COL_MUTED);
    lv_obj_center(ctx->header_icon);
    int32_t hdr_stroke = ui_S(sc, 2.3f);
    if (hdr_stroke < 2) hdr_stroke = 2;
    ctx->header_spinner = ui_spinner_create(ctx->header_bubble, ui_S(sc, 18.0f), hdr_stroke);
    lv_obj_center(ctx->header_spinner);

    lv_obj_t *tcol = make_box(hdr, false);
    lv_obj_set_size(tcol, LV_SIZE_CONTENT, LV_SIZE_CONTENT);
    lv_obj_set_flex_grow(tcol, 1);
    lv_obj_set_layout(tcol, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(tcol, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_flex_align(tcol, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);

    ctx->title_lbl = ui_make_label(tcol, "", f->body_sb, UI_COL_TEXT);
    lv_obj_set_width(ctx->title_lbl, LV_PCT(100));
    lv_label_set_long_mode(ctx->title_lbl, LV_LABEL_LONG_MODE_DOTS);
    ctx->state_lbl = ui_make_label(tcol, "", f->label, UI_COL_MUTED);

    ctx->headline_box = make_box(hdr, false);
    lv_obj_set_size(ctx->headline_box, LV_SIZE_CONTENT, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->headline_box, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->headline_box, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(ctx->headline_box, LV_FLEX_ALIGN_END, LV_FLEX_ALIGN_CENTER,
                          LV_FLEX_ALIGN_CENTER);

    ctx->headline_val = ui_make_label(ctx->headline_box, "", f->large_sb, UI_COL_TEXT);
    lv_obj_set_style_text_letter_space(ctx->headline_val, -ui_S(sc, 0.5f), 0);
    ctx->headline_unit = ui_make_label(ctx->headline_box, "", f->label, UI_COL_MUTED);

    ctx->headline_row = make_box(obj, true);
    lv_obj_set_size(ctx->headline_row, width, ui_S(sc, 30.0f));
    lv_obj_set_style_radius(ctx->headline_row, ui_S(sc, UI_RADIUS_LOGICAL), 0);
    ui_set_press_feedback(ctx->headline_row);
    lv_obj_add_event_cb(ctx->headline_row, press_tap_cb, LV_EVENT_SHORT_CLICKED,
                        &ctx->headline_target);
    lv_obj_add_event_cb(ctx->headline_row, press_hold_cb, LV_EVENT_LONG_PRESSED,
                        &ctx->headline_target);
    ctx->headline_spark = make_box(ctx->headline_row, false);
    lv_obj_set_pos(ctx->headline_spark, ui_S(sc, 12.0f), 0);
    lv_obj_set_size(ctx->headline_spark, width - ui_S(sc, 24.0f), ui_S(sc, 30.0f));
    ui_attach_curve(ctx->headline_spark, NULL);
    ctx->headline_spinner = ui_spinner_create(ctx->headline_row, ui_S(sc, 14.0f), 2);
    lv_obj_set_ignore_layout(ctx->headline_spinner, true);
    lv_obj_align(ctx->headline_spinner, LV_ALIGN_RIGHT_MID, -ui_S(sc, 8.0f), 0);
    lv_obj_set_hidden(ctx->headline_row, true);

    ctx->stats_box = make_box(obj, false);
    lv_obj_set_size(ctx->stats_box, width, 0);
    lv_obj_set_hidden(ctx->stats_box, true);

    ctx->toggles_box = make_box(obj, false);
    lv_obj_set_size(ctx->toggles_box, width, 0);
    lv_obj_set_hidden(ctx->toggles_box, true);

    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, group_delete_cb, LV_EVENT_DELETE, ctx);

    if (g) {
        apply_group(ctx, g);
    }
    return obj;
}

void ui_card_group_update(lv_obj_t *obj, const ui_group_t *g) {
    if (!obj || !g) {
        return;
    }
    group_ctx_t *ctx = (group_ctx_t *)lv_obj_get_user_data(obj);
    if (ctx) {
        apply_group(ctx, g);
    }
}
