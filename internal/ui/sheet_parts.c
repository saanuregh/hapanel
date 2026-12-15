#include "ui_internal.h"

#include <math.h>
#include <stdio.h>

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

/* ---------- 1. HistoryGraph ---------- */

void ui_sheet_build_history(lv_obj_t *parent, int32_t width, const ui_sheet_t *s) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_t *col = lv_obj_create(parent);
    lv_obj_remove_style_all(col);
    lv_obj_set_size(col, width, LV_SIZE_CONTENT);
    lv_obj_set_layout(col, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(col, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(col, ui_S(sc, 8.0f), 0);
    ui_set_scrollable(col, false);

    lv_obj_t *hdr = lv_obj_create(col);
    lv_obj_remove_style_all(hdr);
    lv_obj_set_size(hdr, width, LV_SIZE_CONTENT);
    lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_SPACE_BETWEEN, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    ui_set_scrollable(hdr, false);

    lv_obj_t *cap = ui_make_label(hdr, "LAST 24 HOURS", f->label_sb, UI_COL_MUTED);
    lv_obj_set_style_text_letter_space(cap, ui_S(sc, 0.8f), 0);

    if (s->graph_low && s->graph_low[0] != '\0') {
        char range[96];
        snprintf(range, sizeof(range), "Low %s   High %s", s->graph_low, ui_str(s->graph_high));
        ui_make_label(hdr, range, f->label, UI_COL_MUTED);
    }

    int32_t gh = ui_S(sc, 150.0f);
    lv_obj_t *box = lv_obj_create(col);
    lv_obj_remove_style_all(box);
    lv_obj_set_size(box, width, gh);
    lv_obj_set_style_radius(box, ui_S(sc, 16.0f), 0);
    lv_obj_set_style_bg_color(box, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(box, UI_OPA_WASH, 0);
    ui_set_scrollable(box, false);

    int32_t lh = ui_S(sc, 1.0f);
    if (lh < 1) lh = 1;
    for (int i = 1; i <= 3; i++) {
        lv_obj_t *gl = lv_obj_create(box);
        lv_obj_remove_style_all(gl);
        lv_obj_set_pos(gl, 0, (gh * i) / 4);
        lv_obj_set_size(gl, width, lh);
        lv_obj_set_style_bg_color(gl, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(gl, UI_OPA_GRID, 0);
        ui_set_scrollable(gl, false);
    }

    if (s->has_graph && s->graph.seg_count > 0) {
        int32_t pad_y = ui_S(sc, 14.0f);
        lv_obj_t *curve = lv_obj_create(box);
        lv_obj_remove_style_all(curve);
        lv_obj_set_pos(curve, 0, pad_y);
        lv_obj_set_size(curve, width, gh - 2 * pad_y);
        ui_set_scrollable(curve, false);

        ui_curve_style_t st = {
            .stroke_a = s->accent,
            .stroke_b = s->accent,
            .fill_col = s->accent,
            .fill_opa = 72,
            .stroke_width_logical = 2.2f,
            .draw_now_dot = false,
        };
        ui_attach_curve(curve, &st);
        ui_curve_update(curve, &s->graph, &st);
    } else if (s->loading) {
        lv_obj_t *lbl = ui_make_label(box, "Loading history\xE2\x80\xA6", f->label, UI_COL_MUTED);
        lv_obj_center(lbl);
    } else if (s->timeline && s->timeline_count > 0) {
        int32_t pad_x = ui_S(sc, 12.0f);
        int32_t bar_w = width - 2 * pad_x;
        int32_t bar_h = ui_S(sc, 28.0f);
        lv_obj_t *bar = lv_obj_create(box);
        lv_obj_remove_style_all(bar);
        lv_obj_set_pos(bar, pad_x, (gh - bar_h) / 2);
        lv_obj_set_size(bar, bar_w, bar_h);
        lv_obj_set_style_radius(bar, ui_S(sc, 8.0f), 0);
        lv_obj_set_style_clip_corner(bar, true, 0);
        ui_set_scrollable(bar, false);

        for (int32_t i = 0; i < s->timeline_count; i++) {
            const ui_segment_t *seg = &s->timeline[i];
            int32_t sx = (int32_t)lroundf((float)bar_w * seg->start);
            int32_t sw = (int32_t)lroundf((float)bar_w * seg->fraction) + 1;
            lv_obj_t *rect = lv_obj_create(bar);
            lv_obj_remove_style_all(rect);
            lv_obj_set_pos(rect, sx, 0);
            lv_obj_set_size(rect, sw > 0 ? sw : 1, bar_h);
            lv_obj_set_style_bg_color(rect, ui_color(seg->color), 0);
            lv_obj_set_style_bg_opa(rect, LV_OPA_COVER, 0);
            ui_set_scrollable(rect, false);
        }
    } else {
        lv_obj_t *lbl = ui_make_label(box, "No history in the last day", f->label, UI_COL_MUTED);
        lv_obj_center(lbl);
    }

    lv_obj_t *marks = lv_obj_create(col);
    lv_obj_remove_style_all(marks);
    lv_obj_set_size(marks, width, ui_S(sc, 16.0f));
    ui_set_scrollable(marks, false);

    if (s->graph_times && s->graph_time_count > 0) {
        for (int32_t i = 0; i < s->graph_time_count; i++) {
            const ui_graph_label_t *m = &s->graph_times[i];
            int32_t tw = measure_text_w(m->text, f->caption);
            int32_t mx = clamp_i32((int32_t)lroundf(m->x * (float)width) - tw / 2, 0, width - tw);
            lv_obj_t *ml = ui_make_label(marks, m->text, f->caption, UI_COL_FAINT);
            lv_obj_set_pos(ml, mx, 0);
        }
    }
}

/* ---------- 2. Details Rows ---------- */

void ui_sheet_build_details(lv_obj_t *parent, int32_t width, const ui_sheet_t *s) {
    if (!s->details || s->detail_count <= 0) {
        return;
    }
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t row_h = ui_S(sc, 38.0f);
    int32_t div_h = ui_S(sc, 1.0f);
    if (div_h < 1) div_h = 1;
    int32_t val_max = (int32_t)lroundf((float)width * 0.6f);

    lv_obj_t *col = lv_obj_create(parent);
    lv_obj_remove_style_all(col);
    lv_obj_set_size(col, width, LV_SIZE_CONTENT);
    lv_obj_set_layout(col, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(col, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(col, 0, 0);
    ui_set_scrollable(col, false);

    for (int32_t i = 0; i < s->detail_count; i++) {
        lv_obj_t *row = lv_obj_create(col);
        lv_obj_remove_style_all(row);
        lv_obj_set_size(row, width, row_h);
        ui_set_scrollable(row, false);

        if (i > 0) {
            lv_obj_t *div = lv_obj_create(row);
            lv_obj_remove_style_all(div);
            lv_obj_set_pos(div, 0, 0);
            lv_obj_set_size(div, width, div_h);
            lv_obj_set_style_bg_color(div, ui_color(UI_COL_BRIGHT), 0);
            lv_obj_set_style_bg_opa(div, UI_OPA_GRID, 0);
            ui_set_scrollable(div, false);
        }

        lv_obj_t *inner = lv_obj_create(row);
        lv_obj_remove_style_all(inner);
        lv_obj_set_pos(inner, 0, 0);
        lv_obj_set_size(inner, width, row_h);
        lv_obj_set_layout(inner, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(inner, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(inner, LV_FLEX_ALIGN_SPACE_BETWEEN, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
        ui_set_scrollable(inner, false);

        lv_obj_t *k = ui_make_label(inner, s->details[i].label, f->body, UI_COL_MUTED);
        lv_obj_set_flex_grow(k, 1);

        lv_obj_t *v = ui_make_label(inner, s->details[i].value, f->body, UI_COL_TEXT);
        lv_obj_set_style_max_width(v, val_max, 0);
        lv_obj_set_style_text_align(v, LV_TEXT_ALIGN_RIGHT, 0);
        lv_label_set_long_mode(v, LV_LABEL_LONG_MODE_DOTS);
    }
}
