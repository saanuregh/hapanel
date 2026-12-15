#include "ui_internal.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define MDI_BRIGHTNESS "\xF3\xB0\x83\x9F" /* U+F00DF */
#define MDI_FAN        "\xF3\xB0\x88\x90" /* U+F0210 */
#define MDI_POWER      "\xF3\xB0\x90\xA5" /* U+F0425 */

static ui_rgb_t mix_rgb(ui_rgb_t a, ui_rgb_t b, float t) {
    uint32_t ar = (a >> 16) & 0xffu, ag = (a >> 8) & 0xffu, ab = a & 0xffu;
    uint32_t br = (b >> 16) & 0xffu, bg = (b >> 8) & 0xffu, bb = b & 0xffu;
    uint32_t r = (uint32_t)lroundf((float)ar * (1.0f - t) + (float)br * t);
    uint32_t g = (uint32_t)lroundf((float)ag * (1.0f - t) + (float)bg * t);
    uint32_t bl = (uint32_t)lroundf((float)ab * (1.0f - t) + (float)bb * t);
    return ((r & 0xffu) << 16) | ((g & 0xffu) << 8) | (bl & 0xffu);
}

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

/* ---------- 1. LevelSlider ---------- */

typedef struct {
    float value;
    float dragged;
    bool pressing;
    int32_t steps;
    ui_rgb_t accent;
    lv_obj_t *pct_lbl;
} slider_ctx_t;

static void free_user_data_cb(lv_event_t *e) {
    free(lv_event_get_user_data(e));
}

static float snap_level(float raw, int32_t steps) {
    if (raw < 0.0f) raw = 0.0f;
    if (raw > 1.0f) raw = 1.0f;
    if (steps > 0) {
        return roundf(raw * (float)steps) / (float)steps;
    }
    return raw;
}

static float pointer_level(lv_obj_t *obj, int32_t steps) {
    lv_indev_t *indev = lv_indev_active();
    if (!indev) {
        return 0.0f;
    }
    lv_point_t pt;
    lv_indev_get_point(indev, &pt);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    float w = (float)(a.x2 - a.x1 + 1);
    if (w <= 1.0f) {
        return 0.0f;
    }
    return snap_level((float)(pt.x - a.x1) / w, steps);
}

static void slider_update_pct(slider_ctx_t *ctx) {
    float shown = ctx->pressing ? ctx->dragged : ctx->value;
    char buf[16];
    snprintf(buf, sizeof(buf), "%d%%", (int)lroundf(shown * 100.0f));
    ui_set_label_text(ctx->pct_lbl, buf);
}

static void slider_draw_cb(lv_event_t *e) {
    slider_ctx_t *ctx = (slider_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    float shown = ctx->pressing ? ctx->dragged : ctx->value;
    if (shown <= 0.001f) {
        return;
    }
    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_layer_t *layer = lv_event_get_layer(e);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    float sc = ui_scale();
    float x1 = (float)a.x1;
    float y1 = (float)a.y1;
    float w = (float)(a.x2 - a.x1 + 1);
    float h = (float)(a.y2 - a.y1 + 1);
    float fill_w = w * shown;
    float r = fminf(22.0f * sc, fill_w * 0.5f);

    lv_draw_vector_dsc_t *dsc = lv_draw_vector_dsc_create(layer);
    lv_vector_path_t *p = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_append_rectangle(p, x1, y1, fill_w, h, r, r);

    lv_grad_stop_t stops[2] = {
        { .color = ui_color(ctx->accent), .opa = 115, .frac = 0 },
        { .color = ui_color(ctx->accent), .opa = 242, .frac = 255 },
    };
    lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_COVER);
    lv_draw_vector_dsc_set_fill_linear_gradient(dsc, x1, y1, x1 + fill_w, y1);
    lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, stops, 2);
    lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
    lv_draw_vector_dsc_add_path(dsc, p);
    lv_draw_vector(dsc);

    lv_vector_path_delete(p);
    lv_draw_vector_dsc_delete(dsc);
}

static void slider_input_cb(lv_event_t *e) {
    slider_ctx_t *ctx = (slider_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_event_code_t code = lv_event_get_code(e);
    if (code == LV_EVENT_PRESSED || code == LV_EVENT_PRESSING) {
        ctx->pressing = true;
        ctx->dragged = pointer_level(obj, ctx->steps);
        slider_update_pct(ctx);
        lv_obj_invalidate(obj);
    } else if (code == LV_EVENT_RELEASED) {
        float final_lvl = pointer_level(obj, ctx->steps);
        ctx->pressing = false;
        ctx->value = final_lvl;
        slider_update_pct(ctx);
        lv_obj_invalidate(obj);

        ui_event_t ev;
        memset(&ev, 0, sizeof(ev));
        ev.kind = UI_EVENT_SHEET_LEVEL;
        ev.level = final_lvl;
        ui_push_event(&ev);
    }
}

void ui_sheet_build_slider(lv_obj_t *parent, int32_t width, const ui_sheet_t *s) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t h = ui_S(sc, 64.0f);

    lv_obj_t *box = lv_obj_create(parent);
    lv_obj_remove_style_all(box);
    lv_obj_set_size(box, width, h);
    lv_obj_set_style_radius(box, ui_S(sc, 22.0f), 0);
    lv_obj_set_style_bg_color(box, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(box, UI_OPA_WELL, 0);
    lv_obj_set_clickable(box, true);
    ui_set_scrollable(box, false);

    slider_ctx_t *ctx = (slider_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return;
    }
    ctx->value = s->on ? s->level : 0.0f;
    if (ctx->value < 0.0f) ctx->value = 0.0f;
    if (ctx->value > 1.0f) ctx->value = 1.0f;
    ctx->steps = s->level_steps;
    ctx->accent = s->accent;

    lv_obj_add_event_cb(box, slider_draw_cb, LV_EVENT_DRAW_MAIN, ctx);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_PRESSED, ctx);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_PRESSING, ctx);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_RELEASED, ctx);
    lv_obj_add_event_cb(box, free_user_data_cb, LV_EVENT_DELETE, ctx);

    /* Step marks when 0 < steps <= 10 */
    if (s->level_steps > 0 && s->level_steps <= 10) {
        int32_t tw = ui_S(sc, 2.0f);
        if (tw < 1) tw = 1;
        int32_t th = ui_S(sc, 16.0f);
        for (int32_t i = 1; i < s->level_steps; i++) {
            lv_obj_t *tick = lv_obj_create(box);
            lv_obj_remove_style_all(tick);
            lv_obj_set_pos(tick, (width * i) / s->level_steps - tw / 2, (h - th) / 2);
            lv_obj_set_size(tick, tw, th);
            lv_obj_set_style_radius(tick, tw / 2, 0);
            lv_obj_set_style_bg_color(tick, ui_color(UI_COL_BRIGHT), 0);
            lv_obj_set_style_bg_opa(tick, UI_OPA_HANDLE, 0);
            lv_obj_set_clickable(tick, false);
            ui_set_scrollable(tick, false);
        }
    }

    lv_obj_t *row = lv_obj_create(box);
    lv_obj_remove_style_all(row);
    lv_obj_set_pos(row, 0, 0);
    lv_obj_set_size(row, width, h);
    lv_obj_set_style_pad_hor(row, ui_S(sc, 20.0f), 0);
    lv_obj_set_style_pad_column(row, ui_S(sc, 10.0f), 0);
    lv_obj_set_layout(row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_clickable(row, false);
    ui_set_scrollable(row, false);

    const char *glyph = (s->kind == UI_SHEET_LIGHT) ? MDI_BRIGHTNESS : MDI_FAN;
    ui_make_label(row, glyph, ui_font_icon(22.0f), UI_COL_BRIGHT);

    lv_obj_t *lbl = ui_make_label(row, s->level_label, f->body_sb, UI_COL_BRIGHT);
    lv_obj_set_flex_grow(lbl, 1);

    ctx->pct_lbl = ui_make_label(row, "0%", f->body_sb, UI_COL_BRIGHT);
    slider_update_pct(ctx);
}

/* ---------- 2. Swatches & Presets & Power ---------- */

static void swatch_click_cb(lv_event_t *e) {
    int32_t idx = (int32_t)(intptr_t)lv_event_get_user_data(e);
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = UI_EVENT_SHEET_SWATCH;
    ev.index = idx;
    ui_push_event(&ev);
}

void ui_sheet_build_swatches(lv_obj_t *parent, int32_t width, const ui_sheet_t *s) {
    if (!s->swatches || s->swatch_count <= 0) {
        return;
    }
    float sc = ui_scale();
    int32_t count = s->swatch_count;
    int32_t rows = (count + 8) / 9;
    int32_t cols = (count + rows - 1) / rows;
    int32_t sz = ui_S(sc, 34.0f);
    int32_t row_gap = ui_S(sc, 12.0f);
    int32_t bw = ui_S(sc, 3.0f);
    if (bw < 2) bw = 2;

    lv_obj_t *grid = lv_obj_create(parent);
    lv_obj_remove_style_all(grid);
    lv_obj_set_size(grid, width, rows * sz + (rows - 1) * row_gap);
    ui_set_scrollable(grid, false);

    float cell = (float)width / (float)cols;
    for (int32_t i = 0; i < count; i++) {
        int32_t col = i % cols;
        int32_t row = i / cols;
        int32_t x = (int32_t)lroundf((float)col * cell + (cell - (float)sz) * 0.5f);
        int32_t y = row * (sz + row_gap);

        lv_obj_t *dot = lv_obj_create(grid);
        lv_obj_remove_style_all(dot);
        lv_obj_set_pos(dot, x, y);
        lv_obj_set_size(dot, sz, sz);
        lv_obj_set_style_radius(dot, sz / 2, 0);
        lv_obj_set_style_bg_color(dot, ui_color(s->swatches[i]), 0);
        lv_obj_set_style_bg_opa(dot, LV_OPA_COVER, 0);
        if (i == s->swatch) {
            lv_obj_set_style_border_width(dot, bw, 0);
            lv_obj_set_style_border_color(dot, ui_color(UI_COL_BRIGHT), 0);
            lv_obj_set_style_border_opa(dot, LV_OPA_COVER, 0);
        }
        lv_obj_set_style_opa(dot, 180, LV_STATE_PRESSED);
        lv_obj_set_clickable(dot, true);
        ui_set_scrollable(dot, false);
        lv_obj_add_event_cb(dot, swatch_click_cb, LV_EVENT_CLICKED, (void *)(intptr_t)i);
    }
}

static void preset_click_cb(lv_event_t *e) {
    int32_t idx = (int32_t)(intptr_t)lv_event_get_user_data(e);
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = UI_EVENT_SHEET_PRESET;
    ev.index = idx;
    ui_push_event(&ev);
}

void ui_sheet_build_presets(lv_obj_t *parent, int32_t width, const ui_sheet_t *s) {
    if (!s->presets || s->preset_count <= 0) {
        return;
    }
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t h = ui_S(sc, 40.0f);
    int32_t bw = ui_S(sc, 1.0f);
    if (bw < 1) bw = 1;

    lv_obj_t *row = lv_obj_create(parent);
    lv_obj_remove_style_all(row);
    lv_obj_set_size(row, width, h);
    lv_obj_set_layout(row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
    lv_obj_set_style_pad_column(row, ui_S(sc, 8.0f), 0);
    ui_set_scrollable(row, false);

    for (int32_t i = 0; i < s->preset_count; i++) {
        bool sel = (i == s->preset);
        lv_obj_t *pill = lv_obj_create(row);
        lv_obj_remove_style_all(pill);
        lv_obj_set_height(pill, h);
        lv_obj_set_flex_grow(pill, 1);
        lv_obj_set_style_radius(pill, h / 2, 0);
        if (sel) {
            lv_obj_set_style_bg_color(pill, ui_color(s->accent), 0);
            lv_obj_set_style_bg_opa(pill, 64, 0);
            lv_obj_set_style_border_width(pill, bw, 0);
            lv_obj_set_style_border_color(pill, ui_color(s->accent), 0);
            lv_obj_set_style_border_opa(pill, 153, 0);
            lv_obj_set_style_opa(pill, 180, LV_STATE_PRESSED);
        } else {
            lv_obj_set_style_bg_color(pill, ui_color(UI_COL_BRIGHT), 0);
            lv_obj_set_style_bg_opa(pill, UI_OPA_WELL, 0);
            ui_set_press_feedback(pill);
        }
        lv_obj_set_clickable(pill, true);
        ui_set_scrollable(pill, false);
        lv_obj_add_event_cb(pill, preset_click_cb, LV_EVENT_CLICKED, (void *)(intptr_t)i);

        ui_rgb_t tcol = sel ? mix_rgb(s->accent, UI_COL_BRIGHT, 0.4f) : UI_COL_TEXT;
        lv_obj_t *lbl = ui_make_label(pill, s->presets[i], f->body_sb, tcol);
        lv_obj_center(lbl);
    }
}

static void power_click_cb(lv_event_t *e) {
    (void)e;
    ui_push_simple(UI_EVENT_SHEET_TOGGLE);
}

void ui_sheet_build_power(lv_obj_t *parent, int32_t width, const ui_sheet_t *s) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t sz = ui_S(sc, 64.0f);

    lv_obj_t *row = lv_obj_create(parent);
    lv_obj_remove_style_all(row);
    lv_obj_set_size(row, width, sz);
    lv_obj_set_layout(row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(row, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    ui_set_scrollable(row, false);

    lv_obj_t *btn = lv_obj_create(row);
    lv_obj_remove_style_all(btn);
    lv_obj_set_size(btn, sz, sz);
    lv_obj_set_style_radius(btn, sz / 2, 0);
    if (s->on) {
        lv_obj_set_style_bg_color(btn, ui_color(s->accent), 0);
        lv_obj_set_style_bg_opa(btn, LV_OPA_COVER, 0);
        lv_obj_set_style_opa(btn, 180, LV_STATE_PRESSED);
    } else {
        lv_obj_set_style_bg_color(btn, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(btn, UI_OPA_LINE, 0);
        ui_set_press_feedback(btn);
    }
    lv_obj_set_clickable(btn, true);
    ui_set_scrollable(btn, false);
    lv_obj_add_event_cb(btn, power_click_cb, LV_EVENT_CLICKED, NULL);

    lv_obj_t *ico = ui_make_label(btn, MDI_POWER, f->ico_28,
                                  s->on ? UI_COL_ON_ACCENT : UI_COL_TEXT);
    lv_obj_center(ico);
}

/* ---------- 3. HistoryGraph ---------- */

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

/* ---------- 4. Details Rows ---------- */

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
