#include "ui_internal.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct {
    char entity[96];
    lv_obj_t *bar_seg;
    lv_obj_t *legend_btn;
    lv_obj_t *swatch;
    lv_obj_t *name_lbl;
    lv_obj_t *val_lbl;
    lv_obj_t *share_lbl;
} dist_slot_t;

typedef struct {
    int32_t inner_w;
    lv_obj_t *bar;
    lv_obj_t *legend;
    dist_slot_t *slots;
    int32_t count;
} dist_ctx_t;

static void dist_delete_cb(lv_event_t *e) {
    dist_ctx_t *ctx = (dist_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    free(ctx->slots);
    free(ctx);
}

static void seg_click_cb(lv_event_t *e) {
    dist_slot_t *s = (dist_slot_t *)lv_event_get_user_data(e);
    if (s && s->entity[0] != '\0') {
        ui_push_hold_entity(s->entity);
    }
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

static void rebuild_slots(dist_ctx_t *ctx, int32_t count) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_clean(ctx->bar);
    lv_obj_clean(ctx->legend);
    free(ctx->slots);
    ctx->slots = NULL;
    ctx->count = count;

    if (count <= 0) {
        return;
    }
    ctx->slots = (dist_slot_t *)calloc((size_t)count, sizeof(dist_slot_t));
    if (!ctx->slots) {
        ctx->count = 0;
        return;
    }

    int32_t bar_h = ui_S(sc, 12.0f);
    int32_t sw_sz = ui_S(sc, 8.0f);

    for (int32_t i = 0; i < count; i++) {
        dist_slot_t *s = &ctx->slots[i];

        s->bar_seg = make_box(ctx->bar, false);
        lv_obj_set_size(s->bar_seg, 0, bar_h);
        lv_obj_set_style_bg_opa(s->bar_seg, LV_OPA_COVER, 0);
        lv_obj_set_style_bg_grad_dir(s->bar_seg, LV_GRAD_DIR_HOR, 0);

        s->legend_btn = make_box(ctx->legend, true);
        lv_obj_set_size(s->legend_btn, LV_SIZE_CONTENT, LV_SIZE_CONTENT);
        lv_obj_set_flex_grow(s->legend_btn, 1);
        lv_obj_set_style_radius(s->legend_btn, ui_S(sc, 10.0f), 0);
        lv_obj_set_style_bg_color(s->legend_btn, ui_color(UI_COL_BRIGHT), LV_STATE_PRESSED);
        lv_obj_set_style_bg_opa(s->legend_btn, UI_OPA_PRESSED, LV_STATE_PRESSED);
        lv_obj_set_style_pad_ver(s->legend_btn, ui_S(sc, 2.0f), 0);
        lv_obj_set_style_pad_row(s->legend_btn, ui_S(sc, 2.0f), 0);
        lv_obj_set_layout(s->legend_btn, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(s->legend_btn, LV_FLEX_FLOW_COLUMN);
        lv_obj_add_event_cb(s->legend_btn, seg_click_cb, LV_EVENT_SHORT_CLICKED, s);
        lv_obj_add_event_cb(s->legend_btn, seg_click_cb, LV_EVENT_LONG_PRESSED, s);

        lv_obj_t *top = make_box(s->legend_btn, false);
        lv_obj_set_size(top, LV_PCT(100), LV_SIZE_CONTENT);
        lv_obj_set_layout(top, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(top, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(top, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
        lv_obj_set_style_pad_column(top, ui_S(sc, 5.0f), 0);

        s->swatch = make_box(top, false);
        lv_obj_set_size(s->swatch, sw_sz, sw_sz);
        lv_obj_set_style_radius(s->swatch, ui_S(sc, 3.0f), 0);
        lv_obj_set_style_bg_opa(s->swatch, LV_OPA_COVER, 0);

        s->name_lbl = ui_make_label(top, "", f->label, UI_COL_MUTED);
        lv_obj_set_flex_grow(s->name_lbl, 1);
        lv_label_set_long_mode(s->name_lbl, LV_LABEL_LONG_MODE_DOTS);

        lv_obj_t *bot = make_box(s->legend_btn, false);
        lv_obj_set_size(bot, LV_PCT(100), LV_SIZE_CONTENT);
        lv_obj_set_layout(bot, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(bot, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(bot, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
        lv_obj_set_style_pad_column(bot, ui_S(sc, 4.0f), 0);

        s->val_lbl = ui_make_label(bot, "", f->value_sb, UI_COL_TEXT);
        s->share_lbl = ui_make_label(bot, "", f->caption, UI_COL_MUTED);
    }
}

static ui_rgb_t dim_rgb(ui_rgb_t rgb, float scale) {
    uint32_t r = (uint32_t)lroundf((float)((rgb >> 16) & 0xffu) * scale);
    uint32_t g = (uint32_t)lroundf((float)((rgb >> 8) & 0xffu) * scale);
    uint32_t b = (uint32_t)lroundf((float)(rgb & 0xffu) * scale);
    return (r << 16) | (g << 8) | b;
}

static void apply_dist(dist_ctx_t *ctx, const ui_dist_t *d) {
    float sc = ui_scale();
    int32_t count = (d->segments && d->segment_count > 0) ? d->segment_count : 0;
    if (count != ctx->count) {
        rebuild_slots(ctx, count);
    }
    if (ctx->count <= 0) {
        return;
    }

    int32_t gap = ui_S(sc, 3.0f);
    int32_t usable = ctx->inner_w - (ctx->count - 1) * gap;
    if (usable < 0) usable = 0;

    for (int32_t i = 0; i < ctx->count; i++) {
        const ui_segment_t *seg = &d->segments[i];
        dist_slot_t *s = &ctx->slots[i];

        snprintf(s->entity, sizeof(s->entity), "%s", ui_str(seg->entity));

        int32_t sx = (int32_t)lroundf((float)usable * seg->start) + i * gap;
        int32_t sw = (int32_t)lroundf((float)usable * seg->fraction);
        if (sw < 0) sw = 0;
        lv_obj_set_pos(s->bar_seg, sx, 0);
        lv_obj_set_width(s->bar_seg, sw);
        lv_obj_set_style_bg_color(s->bar_seg, ui_color(dim_rgb(seg->color, 0.85f)), 0);
        lv_obj_set_style_bg_grad_color(s->bar_seg, ui_color(seg->color), 0);

        lv_obj_set_style_bg_color(s->swatch, ui_color(seg->color), 0);
        ui_set_label_text(s->name_lbl, seg->name);
        ui_set_label_text(s->val_lbl, seg->value);
        ui_set_label_text(s->share_lbl, seg->share);
    }
}

lv_obj_t *ui_card_dist_create(lv_obj_t *parent, int page, int section, int card,
                              int32_t width, const ui_dist_t *d) {
    (void)page;
    (void)section;
    (void)card;
    float sc = ui_scale();
    int32_t pad = ui_S(sc, 14.0f);
    int32_t inner_w = width - 2 * pad;
    if (inner_w < 20) inner_w = 20;

    lv_obj_t *obj = ui_make_card(parent, width, LV_SIZE_CONTENT);
    lv_obj_set_clickable(obj, false);
    lv_obj_set_style_pad_left(obj, pad, 0);
    lv_obj_set_style_pad_right(obj, pad, 0);
    lv_obj_set_style_pad_top(obj, pad, 0);
    lv_obj_set_style_pad_bottom(obj, ui_S(sc, 10.0f), 0);
    lv_obj_set_style_pad_row(obj, ui_S(sc, 12.0f), 0);
    lv_obj_set_layout(obj, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(obj, LV_FLEX_FLOW_COLUMN);

    dist_ctx_t *ctx = (dist_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->inner_w = inner_w;

    int32_t bar_h = ui_S(sc, 12.0f);
    ctx->bar = make_box(obj, false);
    lv_obj_set_size(ctx->bar, inner_w, bar_h);
    lv_obj_set_style_radius(ctx->bar, bar_h / 2, 0);
    lv_obj_set_style_bg_color(ctx->bar, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(ctx->bar, UI_OPA_WELL, 0);
    lv_obj_set_style_clip_corner(ctx->bar, true, 0);

    ctx->legend = make_box(obj, false);
    lv_obj_set_size(ctx->legend, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->legend, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->legend, LV_FLEX_FLOW_ROW);
    lv_obj_set_style_pad_column(ctx->legend, ui_S(sc, 6.0f), 0);

    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, dist_delete_cb, LV_EVENT_DELETE, ctx);

    if (d) {
        apply_dist(ctx, d);
    }
    return obj;
}

void ui_card_dist_update(lv_obj_t *obj, const ui_dist_t *d) {
    if (!obj || !d) {
        return;
    }
    dist_ctx_t *ctx = (dist_ctx_t *)lv_obj_get_user_data(obj);
    if (ctx) {
        apply_dist(ctx, d);
    }
}
