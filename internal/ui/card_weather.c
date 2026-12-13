#include "ui_internal.h"

#include <math.h>
#include <stdlib.h>

#define UI_MDI_UMBRELLA "\xF3\xB0\x95\x8A" /* U+F054A */

typedef struct {
    int page;
    int section;
    int card;
    int32_t inner_w;
    bool narrow;

    lv_obj_t *temp_lbl;
    lv_obj_t *unit_lbl;
    lv_obj_t *icon_lbl;
    lv_obj_t *cond_lbl;
    lv_obj_t *rain_row;
    lv_obj_t *rain_lbl;
    lv_obj_t *detail_lbl;

    lv_obj_t *curve_box;
    lv_obj_t *curve_canvas;
    lv_obj_t *marks_layer;
    lv_obj_t **curve_lbls;
    int32_t curve_lbl_count;
    lv_obj_t **hour_lbls;
    int32_t hour_lbl_count;
} weather_ctx_t;

static void weather_delete_cb(lv_event_t *e) {
    weather_ctx_t *ctx = (weather_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    free(ctx->curve_lbls);
    free(ctx->hour_lbls);
    free(ctx);
}

static void weather_open_cb(lv_event_t *e) {
    weather_ctx_t *ctx = (weather_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        ui_push_hold(ctx->page, ctx->section, ctx->card);
    }
}

static lv_obj_t *make_box(lv_obj_t *parent) {
    lv_obj_t *box = lv_obj_create(parent);
    lv_obj_remove_style_all(box);
    lv_obj_set_clickable(box, false);
    ui_set_scrollable(box, false);
    return box;
}

static int32_t clamp_label_x(float frac, int32_t area_w, const char *text, const lv_font_t *font) {
    lv_point_t sz = { 0, 0 };
    if (font && text) {
        lv_text_get_size(&sz, text, font, 0, 0, LV_COORD_MAX, LV_TEXT_FLAG_NONE);
    }
    int32_t x = (int32_t)lroundf(frac * (float)area_w - (float)sz.x * 0.5f);
    if (x < 0) x = 0;
    if (x > area_w - sz.x) x = area_w - sz.x;
    if (x < 0) x = 0;
    return x;
}

static void rebuild_marks(weather_ctx_t *ctx, int32_t cl_count, int32_t hr_count) {
    const ui_fonts_t *f = ui_fonts();
    lv_obj_clean(ctx->marks_layer);
    free(ctx->curve_lbls);
    free(ctx->hour_lbls);
    ctx->curve_lbls = NULL;
    ctx->hour_lbls = NULL;
    ctx->curve_lbl_count = cl_count;
    ctx->hour_lbl_count = hr_count;

    if (cl_count > 0) {
        ctx->curve_lbls = (lv_obj_t **)calloc((size_t)cl_count, sizeof(lv_obj_t *));
        if (ctx->curve_lbls) {
            for (int32_t i = 0; i < cl_count; i++) {
                ctx->curve_lbls[i] = ui_make_label(ctx->marks_layer, "", f->label_sb, UI_COL_BRIGHT);
            }
        } else {
            ctx->curve_lbl_count = 0;
        }
    }
    if (hr_count > 0) {
        ctx->hour_lbls = (lv_obj_t **)calloc((size_t)hr_count, sizeof(lv_obj_t *));
        if (ctx->hour_lbls) {
            for (int32_t i = 0; i < hr_count; i++) {
                ctx->hour_lbls[i] = ui_make_label(ctx->marks_layer, "", f->caption, UI_COL_MUTED);
            }
        } else {
            ctx->hour_lbl_count = 0;
        }
    }
}

static void apply_weather(weather_ctx_t *ctx, const ui_weather_t *w) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    ui_set_label_text(ctx->temp_lbl, w->temperature);
    ui_set_label_text(ctx->unit_lbl, w->unit);
    ui_set_label_text(ctx->icon_lbl, w->icon);
    lv_obj_set_style_text_color(ctx->icon_lbl, ui_color(w->icon_color), 0);
    ui_set_label_text(ctx->cond_lbl, w->condition);

    bool has_rain = w->rain && w->rain[0] != '\0';
    lv_obj_set_hidden(ctx->rain_row, !has_rain);
    if (has_rain) {
        ui_set_label_text(ctx->rain_lbl, w->rain);
    }

    ui_set_label_text(ctx->detail_lbl, w->detail);

    bool show_curve = w->has_curve && w->curve.seg_count > 0;
    lv_obj_set_hidden(ctx->curve_box, !show_curve);
    if (!show_curve) {
        return;
    }

    int32_t cl_cnt = (w->curve_labels && w->curve_label_count > 0) ? w->curve_label_count : 0;
    int32_t hr_cnt = (w->hours && w->hour_count > 0) ? w->hour_count : 0;

    ui_curve_style_t cs = {
        .stroke_a = 0xffe29au,
        .stroke_b = 0xffb35cu,
        .fill_col = 0xffd36au,
        .fill_opa = 71,
        .stroke_width_logical = 2.0f,
        .draw_now_dot = cl_cnt > 0,
    };
    ui_curve_update(ctx->curve_canvas, &w->curve, &cs);

    if (cl_cnt != ctx->curve_lbl_count || hr_cnt != ctx->hour_lbl_count) {
        rebuild_marks(ctx, cl_cnt, hr_cnt);
    }

    int32_t curve_top = ui_S(sc, 16.0f);
    int32_t curve_h = ui_S(sc, 38.0f);
    int32_t total_h = curve_h + ui_S(sc, 32.0f);

    for (int32_t i = 0; i < ctx->curve_lbl_count; i++) {
        const ui_graph_label_t *gl = &w->curve_labels[i];
        const char *txt = ui_str(gl->text);
        ui_set_label_text(ctx->curve_lbls[i], txt);
        int32_t x = clamp_label_x(gl->x, ctx->inner_w, txt, f->label_sb);
        int32_t y = curve_top + (int32_t)lroundf(gl->y * (float)curve_h) - ui_S(sc, 17.0f);
        if (y < 0) y = 0;
        lv_obj_set_pos(ctx->curve_lbls[i], x, y);
    }

    for (int32_t i = 0; i < ctx->hour_lbl_count; i++) {
        const ui_graph_label_t *hl = &w->hours[i];
        const char *txt = ui_str(hl->text);
        ui_set_label_text(ctx->hour_lbls[i], txt);
        int32_t x = clamp_label_x(hl->x, ctx->inner_w, txt, f->caption);
        lv_obj_set_pos(ctx->hour_lbls[i], x, total_h - ui_S(sc, 14.0f));
    }
}

lv_obj_t *ui_card_weather_create(lv_obj_t *parent, int page, int section, int card,
                                 int32_t width, const ui_weather_t *w) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t pad_x = ui_S(sc, 14.0f);
    int32_t inner_w = width - 2 * pad_x;
    if (inner_w < 20) inner_w = 20;

    lv_obj_t *obj = ui_make_card(parent, width, LV_SIZE_CONTENT);
    lv_obj_set_style_bg_opa(obj, UI_OPA_PRESSED + 10, LV_STATE_PRESSED);
    lv_obj_set_style_pad_left(obj, pad_x, 0);
    lv_obj_set_style_pad_right(obj, pad_x, 0);
    lv_obj_set_style_pad_top(obj, ui_S(sc, 10.0f), 0);
    lv_obj_set_style_pad_bottom(obj, ui_S(sc, 12.0f), 0);
    lv_obj_set_style_pad_row(obj, ui_S(sc, 2.0f), 0);
    lv_obj_set_layout(obj, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(obj, LV_FLEX_FLOW_COLUMN);

    weather_ctx_t *ctx = (weather_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->page = page;
    ctx->section = section;
    ctx->card = card;
    ctx->inner_w = inner_w;
    ctx->narrow = width < ui_S(sc, 300.0f);

    lv_obj_t *top = make_box(obj);
    lv_obj_set_size(top, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(top, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(top, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(top, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(top, ui_S(sc, 8.0f), 0);

    lv_obj_t *tbox = make_box(top);
    lv_obj_set_size(tbox, LV_SIZE_CONTENT, LV_SIZE_CONTENT);
    lv_obj_set_layout(tbox, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(tbox, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(tbox, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);

    ctx->temp_lbl = ui_make_label(tbox, "", f->display_sb, UI_COL_BRIGHT);
    lv_obj_set_style_text_letter_space(ctx->temp_lbl, -ui_S(sc, 2.0f), 0);

    ctx->unit_lbl = ui_make_label(tbox, "", f->value, UI_COL_TEXT);
    lv_obj_set_style_pad_top(ctx->unit_lbl, ui_S(sc, 8.0f), 0);

    lv_obj_t *ibox = make_box(top);
    lv_obj_set_size(ibox, ui_S(sc, 50.0f), ui_S(sc, 50.0f));
    ctx->icon_lbl = ui_make_label(ibox, "", f->ico_40, UI_COL_BRIGHT);
    lv_obj_center(ctx->icon_lbl);

    lv_obj_t *rcol = make_box(top);
    lv_obj_set_size(rcol, LV_SIZE_CONTENT, LV_SIZE_CONTENT);
    lv_obj_set_flex_grow(rcol, 1);
    lv_obj_set_layout(rcol, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(rcol, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_flex_align(rcol, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_END, LV_FLEX_ALIGN_END);
    lv_obj_set_style_pad_row(rcol, ui_S(sc, 4.0f), 0);

    if (!ctx->narrow) {
        ctx->cond_lbl = ui_make_label(rcol, "", f->value_sb, UI_COL_BRIGHT);
        lv_obj_set_width(ctx->cond_lbl, LV_PCT(100));
        lv_obj_set_style_text_align(ctx->cond_lbl, LV_TEXT_ALIGN_RIGHT, 0);
        lv_label_set_long_mode(ctx->cond_lbl, LV_LABEL_LONG_MODE_DOTS);
    }

    ctx->rain_row = make_box(rcol);
    lv_obj_set_size(ctx->rain_row, LV_SIZE_CONTENT, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->rain_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->rain_row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(ctx->rain_row, LV_FLEX_ALIGN_END, LV_FLEX_ALIGN_CENTER,
                          LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(ctx->rain_row, ui_S(sc, 5.0f), 0);
    ui_make_label(ctx->rain_row, UI_MDI_UMBRELLA, f->ico_17, UI_COL_RAIN_TEXT);
    ctx->rain_lbl = ui_make_label(ctx->rain_row, "", f->body_sb, UI_COL_RAIN_TEXT);

    if (ctx->narrow) {
        ctx->cond_lbl = ui_make_label(obj, "", f->value_sb, UI_COL_BRIGHT);
        lv_obj_set_width(ctx->cond_lbl, inner_w);
        lv_label_set_long_mode(ctx->cond_lbl, LV_LABEL_LONG_MODE_DOTS);
    }

    ctx->detail_lbl = ui_make_label(obj, "", f->label, UI_COL_MUTED);
    lv_obj_set_width(ctx->detail_lbl, inner_w);
    lv_label_set_long_mode(ctx->detail_lbl, LV_LABEL_LONG_MODE_DOTS);

    int32_t curve_h = ui_S(sc, 38.0f);
    int32_t total_h = curve_h + ui_S(sc, 32.0f);
    ctx->curve_box = make_box(obj);
    lv_obj_set_size(ctx->curve_box, inner_w, total_h);

    ctx->curve_canvas = make_box(ctx->curve_box);
    lv_obj_set_pos(ctx->curve_canvas, 0, ui_S(sc, 16.0f));
    lv_obj_set_size(ctx->curve_canvas, inner_w, curve_h);
    ui_attach_curve(ctx->curve_canvas, NULL);

    ctx->marks_layer = make_box(ctx->curve_box);
    lv_obj_set_pos(ctx->marks_layer, 0, 0);
    lv_obj_set_size(ctx->marks_layer, inner_w, total_h);

    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, weather_open_cb, LV_EVENT_SHORT_CLICKED, ctx);
    lv_obj_add_event_cb(obj, weather_open_cb, LV_EVENT_LONG_PRESSED, ctx);
    lv_obj_add_event_cb(obj, weather_delete_cb, LV_EVENT_DELETE, ctx);

    if (w) {
        apply_weather(ctx, w);
    }
    return obj;
}

void ui_card_weather_update(lv_obj_t *obj, const ui_weather_t *w) {
    if (!obj || !w) {
        return;
    }
    weather_ctx_t *ctx = (weather_ctx_t *)lv_obj_get_user_data(obj);
    if (ctx) {
        apply_weather(ctx, w);
    }
}
