#include "ui_internal.h"

#include <math.h>

static int32_t measure_text_w(const char *text, const lv_font_t *font) {
    if (!text || !text[0] || !font) {
        return 0;
    }
    lv_point_t sz;
    lv_text_get_size(&sz, text, font, 0, 0, LV_COORD_MAX, LV_TEXT_FLAG_NONE);
    return sz.x;
}

static int32_t clamp_i32(int32_t v, int32_t lo, int32_t hi) {
    if (hi < lo) {
        return lo;
    }
    if (v < lo) return lo;
    if (v > hi) return hi;
    return v;
}

void ui_sheet_build_weather(lv_obj_t *parent, int32_t width, const ui_sheet_t *s,
                            lv_obj_t **out_sky) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    const ui_weather_t *w = &s->weather;

    /* Sky + 70px HourCurve */
    int32_t pad = ui_S(sc, 12.0f);
    int32_t curve_h = ui_S(sc, 70.0f);
    int32_t hc_h = curve_h + ui_S(sc, 32.0f);
    int32_t sky_h = hc_h + 2 * pad;
    int32_t inner_w = width - 2 * pad;

    lv_obj_t *sky = lv_obj_create(parent);
    lv_obj_remove_style_all(sky);
    lv_obj_set_size(sky, width, sky_h);
    lv_obj_set_style_radius(sky, ui_S(sc, 20.0f), 0);
    ui_set_scrollable(sky, false);
    ui_attach_weather_sky(sky, 20.0f);
    ui_weather_sky_update(sky, w->scene, w->night, w->sky_top, w->sky_bottom);
    if (out_sky) {
        *out_sky = sky;
    }

    lv_obj_t *hc = lv_obj_create(sky);
    lv_obj_remove_style_all(hc);
    lv_obj_set_pos(hc, pad, pad);
    lv_obj_set_size(hc, inner_w, hc_h);
    ui_set_scrollable(hc, false);

    if (w->has_curve && w->curve.seg_count > 0) {
        lv_obj_t *cv = lv_obj_create(hc);
        lv_obj_remove_style_all(cv);
        lv_obj_set_pos(cv, 0, ui_S(sc, 16.0f));
        lv_obj_set_size(cv, inner_w, curve_h);
        ui_set_scrollable(cv, false);

        ui_curve_style_t cst = {
            .stroke_a = 0xffe29au,
            .stroke_b = 0xffb35cu,
            .fill_col = 0xffd36au,
            .fill_opa = 71,
            .stroke_width_logical = 2.0f,
            .draw_now_dot = (w->curve_label_count > 0),
        };
        ui_attach_curve(cv, &cst);
        ui_curve_update(cv, &w->curve, &cst);

        for (int32_t i = 0; i < w->curve_label_count; i++) {
            const ui_graph_label_t *cl = &w->curve_labels[i];
            int32_t tw = measure_text_w(cl->text, f->label_sb);
            int32_t lx = clamp_i32((int32_t)lroundf(cl->x * (float)inner_w) - tw / 2, 0, inner_w - tw);
            int32_t ly = (int32_t)lroundf(cl->y * (float)curve_h) - ui_S(sc, 17.0f);
            lv_obj_t *lbl = ui_make_label(cv, cl->text, f->label_sb, UI_COL_BRIGHT);
            lv_obj_set_pos(lbl, lx, ly);
        }
    }

    for (int32_t i = 0; i < w->hour_count; i++) {
        const ui_graph_label_t *hl = &w->hours[i];
        int32_t tw = measure_text_w(hl->text, f->caption);
        int32_t hx = clamp_i32((int32_t)lroundf(hl->x * (float)inner_w) - tw / 2, 0, inner_w - tw);
        lv_obj_t *lbl = ui_make_label(hc, hl->text, f->caption, UI_COL_MUTED);
        lv_obj_set_pos(lbl, hx, hc_h - ui_S(sc, 13.0f));
    }

    /* HourStrip */
    if (s->hourly && s->hourly_count > 0) {
        lv_obj_t *strip = lv_obj_create(parent);
        lv_obj_remove_style_all(strip);
        lv_obj_set_size(strip, width, LV_SIZE_CONTENT);
        lv_obj_set_layout(strip, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(strip, LV_FLEX_FLOW_ROW);
        ui_set_scrollable(strip, false);

        int32_t bar_max = ui_S(sc, 28.0f);
        int32_t bar_w = ui_S(sc, 6.0f);
        for (int32_t i = 0; i < s->hourly_count; i++) {
            const ui_hour_t *hr = &s->hourly[i];
            lv_obj_t *col = lv_obj_create(strip);
            lv_obj_remove_style_all(col);
            lv_obj_set_height(col, LV_SIZE_CONTENT);
            lv_obj_set_flex_grow(col, 1);
            lv_obj_set_layout(col, LV_LAYOUT_FLEX);
            lv_obj_set_flex_flow(col, LV_FLEX_FLOW_COLUMN);
            lv_obj_set_flex_align(col, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
            lv_obj_set_style_pad_row(col, ui_S(sc, 4.0f), 0);
            ui_set_scrollable(col, false);

            ui_make_label(col, hr->time, f->caption, UI_COL_MUTED);
            lv_obj_t *ico = ui_make_label(col, hr->icon, f->ico_20, hr->icon_color);
            lv_obj_set_height(ico, ui_S(sc, 24.0f));
            ui_make_label(col, hr->temperature, f->body_sb, UI_COL_TEXT);

            lv_obj_t *well = lv_obj_create(col);
            lv_obj_remove_style_all(well);
            lv_obj_set_size(well, bar_w, bar_max);
            ui_set_scrollable(well, false);

            float rc = hr->rain_chance;
            if (rc < 0.0f) rc = 0.0f;
            if (rc > 1.0f) rc = 1.0f;
            int32_t rh = (int32_t)lroundf((float)bar_max * rc);
            if (rh > 0) {
                lv_obj_t *bar = lv_obj_create(well);
                lv_obj_remove_style_all(bar);
                lv_obj_set_pos(bar, 0, bar_max - rh);
                lv_obj_set_size(bar, bar_w, rh);
                lv_obj_set_style_radius(bar, bar_w / 2, 0);
                lv_obj_set_style_bg_color(bar, ui_color(UI_COL_RAIN_BAR), 0);
                lv_obj_set_style_bg_opa(bar, LV_OPA_COVER, 0);
                ui_set_scrollable(bar, false);
            }
        }
    }

    /* 7-day DayRow list */
    if (s->daily && s->daily_count > 0) {
        lv_obj_t *days = lv_obj_create(parent);
        lv_obj_remove_style_all(days);
        lv_obj_set_size(days, width, LV_SIZE_CONTENT);
        lv_obj_set_layout(days, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(days, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_style_pad_row(days, 0, 0);
        ui_set_scrollable(days, false);

        lv_font_t *day_ico_f = ui_font_icon(22.0f);
        lv_font_t *rain_f = ui_font_inter(13.5f, 500);
        int32_t row_h = ui_S(sc, 42.0f);
        int32_t gap = ui_S(sc, 10.0f);
        int32_t w_day = ui_S(sc, 64.0f);
        int32_t w_ico = ui_S(sc, 28.0f);
        int32_t w_rain = ui_S(sc, 44.0f);
        int32_t w_temp = ui_S(sc, 38.0f);
        int32_t bar_w = width - w_day - w_ico - w_rain - 2 * w_temp - 5 * gap;
        if (bar_w < ui_S(sc, 24.0f)) bar_w = ui_S(sc, 24.0f);
        int32_t bar_h = ui_S(sc, 5.0f);
        if (bar_h < 3) bar_h = 3;

        for (int32_t i = 0; i < s->daily_count; i++) {
            const ui_day_t *d = &s->daily[i];
            lv_obj_t *row = lv_obj_create(days);
            lv_obj_remove_style_all(row);
            lv_obj_set_size(row, width, row_h);
            lv_obj_set_layout(row, LV_LAYOUT_FLEX);
            lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
            lv_obj_set_flex_align(row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
            lv_obj_set_style_pad_column(row, gap, 0);
            ui_set_scrollable(row, false);

            lv_obj_t *dl = ui_make_label(row, d->label, f->body, UI_COL_TEXT);
            lv_obj_set_width(dl, w_day);

            lv_obj_t *di = ui_make_label(row, d->icon, day_ico_f, d->icon_color);
            lv_obj_set_width(di, w_ico);
            lv_obj_set_style_text_align(di, LV_TEXT_ALIGN_CENTER, 0);

            lv_obj_t *dr = ui_make_label(row, d->rain, rain_f, UI_COL_RAIN);
            lv_obj_set_width(dr, w_rain);

            lv_obj_t *dlo = ui_make_label(row, d->low, f->body, UI_COL_MUTED);
            lv_obj_set_width(dlo, w_temp);
            lv_obj_set_style_text_align(dlo, LV_TEXT_ALIGN_RIGHT, 0);

            lv_obj_t *track = lv_obj_create(row);
            lv_obj_remove_style_all(track);
            lv_obj_set_size(track, bar_w, bar_h);
            lv_obj_set_flex_grow(track, 1);
            lv_obj_set_style_radius(track, bar_h / 2, 0);
            lv_obj_set_style_bg_color(track, ui_color(UI_COL_BRIGHT), 0);
            lv_obj_set_style_bg_opa(track, UI_OPA_BORDER, 0);
            ui_set_scrollable(track, false);

            float from = d->from < 0.0f ? 0.0f : (d->from > 1.0f ? 1.0f : d->from);
            float to = d->to < from ? from : (d->to > 1.0f ? 1.0f : d->to);
            int32_t sx = (int32_t)lroundf((float)bar_w * from);
            int32_t sw = (int32_t)lroundf((float)bar_w * (to - from));
            if (sw < bar_h) sw = bar_h;
            lv_obj_t *span = lv_obj_create(track);
            lv_obj_remove_style_all(span);
            lv_obj_set_pos(span, sx, 0);
            lv_obj_set_size(span, sw, bar_h);
            lv_obj_set_style_radius(span, bar_h / 2, 0);
            lv_obj_set_style_bg_color(span, ui_color(0x7cc4ffu), 0);
            lv_obj_set_style_bg_grad_color(span, ui_color(0xffb35cu), 0);
            lv_obj_set_style_bg_grad_dir(span, LV_GRAD_DIR_HOR, 0);
            lv_obj_set_style_bg_opa(span, LV_OPA_COVER, 0);
            ui_set_scrollable(span, false);

            lv_obj_t *dhi = ui_make_label(row, d->high, f->body_sb, UI_COL_TEXT);
            lv_obj_set_width(dhi, w_temp);
        }
    }
}
