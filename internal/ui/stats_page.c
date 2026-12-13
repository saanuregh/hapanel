#include "ui_internal.h"

#include <stdlib.h>

typedef struct {
    lv_obj_t *card;
    lv_obj_t *bubble;
    lv_obj_t *glyph_lbl;
    lv_obj_t *label_lbl;
    lv_obj_t *value_lbl;
} stat_tile_slot_t;

typedef struct {
    int32_t grid_w;
    lv_obj_t *grid;
    stat_tile_slot_t *slots;
    int count;
} stats_ctx_t;

static void stats_delete_cb(lv_event_t *e) {
    stats_ctx_t *ctx = (stats_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    free(ctx->slots);
    free(ctx);
}

static ui_rgb_t tone_color(ui_stat_tone_t tone) {
    switch (tone) {
    case UI_STAT_GOOD: return UI_COL_GOOD;
    case UI_STAT_WARN: return UI_COL_WARN;
    case UI_STAT_BAD:  return UI_COL_BAD;
    case UI_STAT_PLAIN:
    default:           return UI_COL_MUTED;
    }
}

static void rebuild_tiles(stats_ctx_t *ctx, int count) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_clean(ctx->grid);
    free(ctx->slots);
    ctx->slots = NULL;
    ctx->count = count;

    if (count <= 0) {
        lv_obj_set_height(ctx->grid, 0);
        return;
    }

    int32_t gap = ui_S(sc, UI_GAP_LOGICAL);
    int32_t tile_h = ui_S(sc, 88.0f);
    int32_t col_w = (ctx->grid_w - gap) / 2;
    int32_t rows = (count + 1) / 2;
    int32_t grid_h = rows * (tile_h + gap) - gap;
    lv_obj_set_size(ctx->grid, ctx->grid_w, grid_h);

    ctx->slots = (stat_tile_slot_t *)calloc((size_t)count, sizeof(stat_tile_slot_t));
    if (!ctx->slots) {
        ctx->count = 0;
        return;
    }

    int32_t bsz = ui_S(sc, 30.0f);
    int32_t pad = ui_S(sc, 14.0f);

    for (int i = 0; i < count; i++) {
        stat_tile_slot_t *s = &ctx->slots[i];

        s->card = ui_make_card(ctx->grid, col_w, tile_h);
        lv_obj_set_clickable(s->card, false);
        lv_obj_set_pos(s->card, (i % 2) * (col_w + gap), (i / 2) * (tile_h + gap));

        s->bubble = lv_obj_create(s->card);
        lv_obj_remove_style_all(s->bubble);
        lv_obj_set_clickable(s->bubble, false);
        ui_set_scrollable(s->bubble, false);
        lv_obj_set_size(s->bubble, bsz, bsz);
        lv_obj_set_pos(s->bubble, col_w - bsz - ui_S(sc, 12.0f), ui_S(sc, 12.0f));
        lv_obj_set_style_radius(s->bubble, bsz / 2, 0);

        s->glyph_lbl = ui_make_label(s->bubble, "", f->ico_17, UI_COL_MUTED);
        lv_obj_center(s->glyph_lbl);

        int32_t lw = col_w - pad - ui_S(sc, 50.0f);
        if (lw < 10) lw = 10;
        s->label_lbl = ui_make_label(s->card, "", ui_font_inter(13.5f, 500), UI_COL_MUTED);
        lv_obj_set_pos(s->label_lbl, pad, ui_S(sc, 18.0f));
        lv_obj_set_width(s->label_lbl, lw);
        lv_label_set_long_mode(s->label_lbl, LV_LABEL_LONG_MODE_DOTS);

        int32_t vw = col_w - 2 * pad;
        if (vw < 10) vw = 10;
        s->value_lbl = ui_make_label(s->card, "", f->value_sb, UI_COL_TEXT);
        lv_obj_set_width(s->value_lbl, vw);
        lv_label_set_long_mode(s->value_lbl, LV_LABEL_LONG_MODE_DOTS);
        lv_obj_align(s->value_lbl, LV_ALIGN_BOTTOM_LEFT, pad, -pad);
    }
}

lv_obj_t *ui_stats_page_create(lv_obj_t *parent, int32_t width) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t margin = ui_S(sc, UI_MARGIN_LOGICAL);
    int32_t gap = ui_S(sc, UI_GAP_LOGICAL);
    int32_t grid_w = width - 2 * margin;
    if (grid_w < 20) grid_w = 20;

    lv_obj_t *obj = lv_obj_create(parent);
    lv_obj_remove_style_all(obj);
    lv_obj_set_size(obj, width, LV_SIZE_CONTENT);
    ui_set_scrollable(obj, false);
    lv_obj_set_style_pad_left(obj, margin, 0);
    lv_obj_set_style_pad_right(obj, margin, 0);
    lv_obj_set_style_pad_top(obj, ui_S(sc, 4.0f), 0);
    lv_obj_set_style_pad_bottom(obj, margin, 0);
    lv_obj_set_style_pad_row(obj, gap, 0);
    lv_obj_set_layout(obj, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(obj, LV_FLEX_FLOW_COLUMN);

    lv_obj_t *hdr = lv_obj_create(obj);
    lv_obj_remove_style_all(hdr);
    lv_obj_set_size(hdr, grid_w, ui_S(sc, 34.0f));
    ui_set_scrollable(hdr, false);
    lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    ui_make_label(hdr, "Panel stats", f->heading_b, UI_COL_TEXT);

    stats_ctx_t *ctx = (stats_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->grid_w = grid_w;
    ctx->grid = lv_obj_create(obj);
    lv_obj_remove_style_all(ctx->grid);
    lv_obj_set_size(ctx->grid, grid_w, 0);
    ui_set_scrollable(ctx->grid, false);

    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, stats_delete_cb, LV_EVENT_DELETE, ctx);
    return obj;
}

void ui_stats_page_update(lv_obj_t *obj, const ui_stat_tile_t *tiles, int count) {
    if (!obj) {
        return;
    }
    stats_ctx_t *ctx = (stats_ctx_t *)lv_obj_get_user_data(obj);
    if (!ctx) {
        return;
    }
    int n = (tiles && count > 0) ? count : 0;
    if (n != ctx->count) {
        rebuild_tiles(ctx, n);
    }
    for (int i = 0; i < ctx->count; i++) {
        const ui_stat_tile_t *t = &tiles[i];
        stat_tile_slot_t *s = &ctx->slots[i];
        bool lit = (t->tone != UI_STAT_PLAIN);
        ui_rgb_t accent = tone_color(t->tone);

        lv_obj_set_style_bg_color(s->bubble, ui_color(lit ? accent : UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(s->bubble, lit ? 56 : UI_OPA_WELL, 0);
        ui_set_label_text(s->glyph_lbl, t->glyph);
        lv_obj_set_style_text_color(s->glyph_lbl, ui_color(lit ? accent : UI_COL_MUTED), 0);
        ui_set_label_text(s->label_lbl, t->label);
        ui_set_label_text(s->value_lbl, t->value);
    }
}
