#include "ui_internal.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define MDI_BRIGHTNESS "\xF3\xB0\x83\x9F" /* U+F00DF */
#define MDI_FAN        "\xF3\xB0\x88\x90" /* U+F0210 */
#define MDI_POWER      "\xF3\xB0\x90\xA5" /* U+F0425 */

typedef struct {
    lv_obj_t *dot;
    lv_obj_t *spin;
    ui_rgb_t color;
} swatch_slot_t;

typedef struct {
    lv_obj_t *pill;
    lv_obj_t *lbl;
    lv_obj_t *spin;
    int8_t press_mode;
} preset_slot_t;

struct ui_sheet_controls {
    ui_sheet_kind_t kind;

    lv_obj_t *slider_box;
    lv_obj_t *slider_icon;
    lv_obj_t *slider_spin;
    lv_obj_t *slider_lbl;
    lv_obj_t *slider_pct;
    lv_obj_t *big_val_lbl;
    float slider_value;
    float slider_dragged;
    bool slider_pressing;
    int32_t slider_steps;
    ui_rgb_t slider_accent;
    char saved_big_val[64];

    int32_t swatch_count;
    swatch_slot_t *swatches;

    int32_t preset_count;
    preset_slot_t *presets;

    lv_obj_t *power_btn;
    lv_obj_t *power_icon;
    lv_obj_t *power_spin;
    int8_t power_press_mode;
};

static lv_obj_t *make_box(lv_obj_t *parent, int32_t w, int32_t h) {
    lv_obj_t *o = lv_obj_create(parent);
    lv_obj_remove_style_all(o);
    if (w >= 0) lv_obj_set_width(o, w);
    if (h >= 0) lv_obj_set_height(o, h);
    ui_set_scrollable(o, false);
    return o;
}

static void set_bg(lv_obj_t *obj, ui_rgb_t col, lv_opa_t opa) {
    lv_obj_set_style_bg_color(obj, ui_color(col), 0);
    lv_obj_set_style_bg_opa(obj, opa, 0);
}

static void set_border(lv_obj_t *obj, int32_t w, ui_rgb_t col, lv_opa_t opa) {
    lv_obj_set_style_border_width(obj, w, 0);
    if (w > 0) {
        lv_obj_set_style_border_color(obj, ui_color(col), 0);
        lv_obj_set_style_border_opa(obj, opa, 0);
    }
}

static void set_press_style(lv_obj_t *obj, bool use_opa) {
    if (use_opa) {
        lv_obj_remove_local_style_prop(obj, LV_STYLE_BG_COLOR, LV_STATE_PRESSED);
        lv_obj_remove_local_style_prop(obj, LV_STYLE_BG_OPA, LV_STATE_PRESSED);
        lv_obj_remove_local_style_prop(obj, LV_STYLE_BORDER_COLOR, LV_STATE_PRESSED);
        lv_obj_remove_local_style_prop(obj, LV_STYLE_BORDER_OPA, LV_STATE_PRESSED);
        ui_set_press_opa_feedback(obj);
    } else {
        lv_obj_remove_local_style_prop(obj, LV_STYLE_OPA, LV_STATE_PRESSED);
        ui_set_press_feedback(obj);
    }
}

static ui_rgb_t swatch_spinner_color(ui_rgb_t rgb) {
    float r = (float)((rgb >> 16) & 0xffu);
    float g = (float)((rgb >> 8) & 0xffu);
    float b = (float)(rgb & 0xffu);
    return (0.299f * r + 0.587f * g + 0.114f * b > 155.0f) ? UI_COL_ON_ACCENT : UI_COL_BRIGHT;
}

static void push_index_event(ui_event_kind_t kind, int32_t idx) {
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = kind;
    ev.index = idx;
    ui_push_event(&ev);
}

/* ---------- 1. LevelSlider ---------- */

static float pointer_level(lv_obj_t *obj, int32_t steps) {
    lv_indev_t *indev = lv_indev_active();
    if (!indev) return 0.0f;
    lv_point_t pt;
    lv_indev_get_point(indev, &pt);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    float w = (float)(a.x2 - a.x1 + 1);
    if (w <= 1.0f) return 0.0f;
    float raw = (float)(pt.x - a.x1) / w;
    if (raw < 0.0f) raw = 0.0f;
    if (raw > 1.0f) raw = 1.0f;
    return steps > 0 ? roundf(raw * (float)steps) / (float)steps : raw;
}

static void slider_update_pct(ui_sheet_controls_t *ctrl, bool sync_big_val) {
    float shown = ctrl->slider_pressing ? ctrl->slider_dragged : ctrl->slider_value;
    char buf[16];
    snprintf(buf, sizeof(buf), "%d%%", (int)lroundf(shown * 100.0f));
    ui_set_label_text(ctrl->slider_pct, buf);
    if (sync_big_val && ctrl->big_val_lbl) {
        ui_set_label_text(ctrl->big_val_lbl, buf);
    }
}

static void slider_draw_cb(lv_event_t *e) {
    ui_sheet_controls_t *ctrl = (ui_sheet_controls_t *)lv_event_get_user_data(e);
    if (!ctrl) return;
    float shown = ctrl->slider_pressing ? ctrl->slider_dragged : ctrl->slider_value;
    if (shown <= 0.001f) return;

    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_layer_t *layer = lv_event_get_layer(e);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    float x1 = (float)a.x1, y1 = (float)a.y1;
    float w = (float)(a.x2 - a.x1 + 1), h = (float)(a.y2 - a.y1 + 1);
    float fill_w = w * shown;
    float r = fminf(22.0f * ui_scale(), fill_w * 0.5f);

    lv_draw_vector_dsc_t *dsc = lv_draw_vector_dsc_create(layer);
    lv_vector_path_t *p = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_append_rectangle(p, x1, y1, fill_w, h, r, r);

    lv_grad_stop_t stops[2] = {
        { .color = ui_color(ctrl->slider_accent), .opa = 115, .frac = 0 },
        { .color = ui_color(ctrl->slider_accent), .opa = 242, .frac = 255 },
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
    ui_sheet_controls_t *ctrl = (ui_sheet_controls_t *)lv_event_get_user_data(e);
    if (!ctrl) return;
    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_event_code_t code = lv_event_get_code(e);
    if (code == LV_EVENT_PRESSED || code == LV_EVENT_PRESSING) {
        ctrl->slider_pressing = true;
        ctrl->slider_dragged = pointer_level(obj, ctrl->slider_steps);
        slider_update_pct(ctrl, true);
        lv_obj_invalidate(obj);
    } else if (code == LV_EVENT_RELEASED) {
        float final_lvl = pointer_level(obj, ctrl->slider_steps);
        ctrl->slider_pressing = false;
        ctrl->slider_value = final_lvl;
        slider_update_pct(ctrl, true);
        lv_obj_invalidate(obj);

        ui_event_t ev;
        memset(&ev, 0, sizeof(ev));
        ev.kind = UI_EVENT_SHEET_LEVEL;
        ev.level = final_lvl;
        ui_push_event(&ev);
    } else if (code == LV_EVENT_PRESS_LOST && ctrl->slider_pressing) {
        ctrl->slider_pressing = false;
        slider_update_pct(ctrl, false);
        if (ctrl->big_val_lbl && ctrl->saved_big_val[0] != '\0') {
            ui_set_label_text(ctrl->big_val_lbl, ctrl->saved_big_val);
        }
        lv_obj_invalidate(obj);
    }
}

static void build_slider(ui_sheet_controls_t *ctrl, lv_obj_t *parent, int32_t width,
                         lv_obj_t *big_val_lbl, const ui_sheet_t *s) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t h = ui_S(sc, 64.0f);

    lv_obj_t *box = make_box(parent, width, h);
    lv_obj_set_style_radius(box, ui_S(sc, 22.0f), 0);
    set_bg(box, UI_COL_BRIGHT, UI_OPA_WELL);
    lv_obj_set_clickable(box, true);

    ctrl->slider_box = box;
    ctrl->big_val_lbl = big_val_lbl;
    ctrl->slider_value = -1.0f;
    ctrl->slider_steps = s->level_steps;
    ctrl->slider_accent = s->accent;

    lv_obj_add_event_cb(box, slider_draw_cb, LV_EVENT_DRAW_MAIN, ctrl);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_PRESSED, ctrl);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_PRESSING, ctrl);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_RELEASED, ctrl);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_PRESS_LOST, ctrl);

    if (s->level_steps > 0 && s->level_steps <= 10) {
        int32_t tw = ui_S(sc, 2.0f);
        if (tw < 1) tw = 1;
        int32_t th = ui_S(sc, 16.0f);
        for (int32_t i = 1; i < s->level_steps; i++) {
            lv_obj_t *tick = make_box(box, tw, th);
            lv_obj_set_pos(tick, (width * i) / s->level_steps - tw / 2, (h - th) / 2);
            lv_obj_set_style_radius(tick, tw / 2, 0);
            set_bg(tick, UI_COL_BRIGHT, UI_OPA_HANDLE);
            lv_obj_set_clickable(tick, false);
        }
    }

    lv_obj_t *row = make_box(box, width, h);
    lv_obj_set_pos(row, 0, 0);
    lv_obj_set_style_pad_hor(row, ui_S(sc, 20.0f), 0);
    lv_obj_set_style_pad_column(row, ui_S(sc, 10.0f), 0);
    lv_obj_set_layout(row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_clickable(row, false);

    int32_t ico_sz = ui_S(sc, 22.0f);
    lv_obj_t *ico_box = make_box(row, ico_sz, ico_sz);
    lv_obj_set_clickable(ico_box, false);

    const char *glyph = (s->kind == UI_SHEET_LIGHT) ? MDI_BRIGHTNESS : MDI_FAN;
    ctrl->slider_icon = ui_make_label(ico_box, glyph, ui_font_icon(22.0f), UI_COL_BRIGHT);
    lv_obj_center(ctrl->slider_icon);

    int32_t spin_sw = ui_S(sc, 2.5f);
    ctrl->slider_spin = ui_spinner_create(ico_box, ico_sz, spin_sw < 2 ? 2 : spin_sw);
    lv_obj_center(ctrl->slider_spin);

    ctrl->slider_lbl = ui_make_label(row, s->level_label, f->body_sb, UI_COL_BRIGHT);
    lv_obj_set_flex_grow(ctrl->slider_lbl, 1);
    ctrl->slider_pct = ui_make_label(row, "0%", f->body_sb, UI_COL_BRIGHT);
}

/* ---------- 2. Swatches & Presets & Power ---------- */

static void swatch_click_cb(lv_event_t *e) {
    push_index_event(UI_EVENT_SHEET_SWATCH, (int32_t)(intptr_t)lv_event_get_user_data(e));
}

static void build_swatches(ui_sheet_controls_t *ctrl, lv_obj_t *parent, int32_t width,
                           const ui_sheet_t *s) {
    if (!s->swatches || s->swatch_count <= 0) return;
    float sc = ui_scale();
    int32_t count = s->swatch_count;
    int32_t rows = (count + 8) / 9;
    int32_t cols = (count + rows - 1) / rows;
    int32_t sz = ui_S(sc, 34.0f), row_gap = ui_S(sc, 12.0f);
    int32_t sp_sz = ui_S(sc, 20.0f), sp_sw = ui_S(sc, 2.4f);
    if (sp_sw < 2) sp_sw = 2;

    ctrl->swatches = (swatch_slot_t *)calloc((size_t)count, sizeof(swatch_slot_t));
    if (!ctrl->swatches) return;
    ctrl->swatch_count = count;

    lv_obj_t *grid = make_box(parent, width, rows * sz + (rows - 1) * row_gap);
    float cell = (float)width / (float)cols;
    for (int32_t i = 0; i < count; i++) {
        int32_t x = (int32_t)lroundf((float)(i % cols) * cell + (cell - (float)sz) * 0.5f);
        int32_t y = (i / cols) * (sz + row_gap);

        lv_obj_t *dot = make_box(grid, sz, sz);
        lv_obj_set_pos(dot, x, y);
        lv_obj_set_style_radius(dot, sz / 2, 0);
        lv_obj_set_style_bg_opa(dot, LV_OPA_COVER, 0);
        ui_set_press_opa_feedback(dot);
        lv_obj_set_clickable(dot, true);
        lv_obj_add_event_cb(dot, swatch_click_cb, LV_EVENT_CLICKED, (void *)(intptr_t)i);

        lv_obj_t *spin = ui_spinner_create(dot, sp_sz, sp_sw);
        lv_obj_center(spin);
        ctrl->swatches[i] = (swatch_slot_t){ .dot = dot, .spin = spin };
    }
}

static void preset_click_cb(lv_event_t *e) {
    push_index_event(UI_EVENT_SHEET_PRESET, (int32_t)(intptr_t)lv_event_get_user_data(e));
}

static void build_presets(ui_sheet_controls_t *ctrl, lv_obj_t *parent, int32_t width,
                          const ui_sheet_t *s) {
    if (!s->presets || s->preset_count <= 0) return;
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t count = s->preset_count, h = ui_S(sc, 40.0f);
    int32_t sp_sz = ui_S(sc, 18.0f), sp_sw = ui_S(sc, 2.3f);
    if (sp_sw < 2) sp_sw = 2;

    ctrl->presets = (preset_slot_t *)calloc((size_t)count, sizeof(preset_slot_t));
    if (!ctrl->presets) return;
    ctrl->preset_count = count;

    lv_obj_t *row = make_box(parent, width, h);
    lv_obj_set_layout(row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
    lv_obj_set_style_pad_column(row, ui_S(sc, 8.0f), 0);

    for (int32_t i = 0; i < count; i++) {
        lv_obj_t *pill = make_box(row, -1, h);
        lv_obj_set_flex_grow(pill, 1);
        lv_obj_set_style_radius(pill, h / 2, 0);
        lv_obj_set_clickable(pill, true);
        lv_obj_add_event_cb(pill, preset_click_cb, LV_EVENT_CLICKED, (void *)(intptr_t)i);

        lv_obj_t *lbl = ui_make_label(pill, s->presets[i], f->body_sb, UI_COL_TEXT);
        lv_obj_center(lbl);
        lv_obj_t *spin = ui_spinner_create(pill, sp_sz, sp_sw);
        lv_obj_center(spin);

        ctrl->presets[i] = (preset_slot_t){
            .pill = pill, .lbl = lbl, .spin = spin, .press_mode = -1,
        };
    }
}

static void power_click_cb(lv_event_t *e) {
    (void)e;
    ui_push_simple(UI_EVENT_SHEET_TOGGLE);
}

static void build_power(ui_sheet_controls_t *ctrl, lv_obj_t *parent, int32_t width) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t sz = ui_S(sc, 64.0f), sp_sz = ui_S(sc, 28.0f), sp_sw = ui_S(sc, 2.8f);
    if (sp_sw < 2) sp_sw = 2;

    lv_obj_t *row = make_box(parent, width, sz);
    lv_obj_set_layout(row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(row, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);

    lv_obj_t *btn = make_box(row, sz, sz);
    lv_obj_set_style_radius(btn, sz / 2, 0);
    lv_obj_set_clickable(btn, true);
    lv_obj_add_event_cb(btn, power_click_cb, LV_EVENT_CLICKED, NULL);

    ctrl->power_btn = btn;
    ctrl->power_icon = ui_make_label(btn, MDI_POWER, f->ico_28, UI_COL_TEXT);
    lv_obj_center(ctrl->power_icon);
    ctrl->power_spin = ui_spinner_create(btn, sp_sz, sp_sw);
    lv_obj_center(ctrl->power_spin);
    ctrl->power_press_mode = -1;
}

/* ---------- 3. Public Controls Lifecycle ---------- */

ui_sheet_controls_t *ui_sheet_controls_build(lv_obj_t *parent, int32_t width,
                                             lv_obj_t *big_val_lbl, const ui_sheet_t *s) {
    bool want_slider = (s->kind == UI_SHEET_LIGHT || s->kind == UI_SHEET_FAN);
    bool want_swatches = (s->swatches && s->swatch_count > 0);
    bool want_presets = (s->presets && s->preset_count > 0);
    if (!want_slider && !want_swatches && !want_presets && !s->can_toggle) {
        return NULL;
    }

    ui_sheet_controls_t *ctrl = (ui_sheet_controls_t *)calloc(1, sizeof(*ctrl));
    if (!ctrl) return NULL;
    ctrl->kind = s->kind;

    if (want_slider) build_slider(ctrl, parent, width, big_val_lbl, s);
    if (want_swatches) build_swatches(ctrl, parent, width, s);
    if (want_presets) build_presets(ctrl, parent, width, s);
    if (s->can_toggle) build_power(ctrl, parent, width);

    ui_sheet_controls_update(ctrl, s);
    return ctrl;
}

static void update_slider(ui_sheet_controls_t *ctrl, const ui_sheet_t *s, float sc) {
    snprintf(ctrl->saved_big_val, sizeof(ctrl->saved_big_val), "%s", ui_str(s->value));
    ui_set_label_text(ctrl->slider_lbl, s->level_label);

    if (!ctrl->slider_pressing && s->level_action != UI_ACTION_BUSY) {
        float val = s->on ? s->level : 0.0f;
        if (val < 0.0f) val = 0.0f;
        if (val > 1.0f) val = 1.0f;
        if (fabsf(ctrl->slider_value - val) > 0.0005f || ctrl->slider_accent != s->accent) {
            ctrl->slider_value = val;
            ctrl->slider_accent = s->accent;
            lv_obj_invalidate(ctrl->slider_box);
        }
        slider_update_pct(ctrl, false);
    } else if (ctrl->slider_accent != s->accent) {
        ctrl->slider_accent = s->accent;
        lv_obj_invalidate(ctrl->slider_box);
    }

    const char *glyph = (ctrl->kind == UI_SHEET_LIGHT) ? MDI_BRIGHTNESS : MDI_FAN;
    if (s->level_action == UI_ACTION_BUSY) {
        lv_obj_set_hidden(ctrl->slider_icon, true);
        ui_spinner_set_active(ctrl->slider_spin, true, UI_COL_BRIGHT);
        set_border(ctrl->slider_box, 0, 0, 0);
    } else if (s->level_action == UI_ACTION_ERROR) {
        ui_spinner_set_active(ctrl->slider_spin, false, UI_COL_BRIGHT);
        ui_set_label_text(ctrl->slider_icon, UI_MDI_ERROR);
        lv_obj_set_style_text_color(ctrl->slider_icon, ui_color(UI_COL_BAD), 0);
        lv_obj_set_hidden(ctrl->slider_icon, false);
        int32_t bw = ui_S(sc, 1.5f);
        set_border(ctrl->slider_box, bw < 1 ? 1 : bw, UI_COL_BAD, UI_OPA_ERR_BDR);
    } else {
        ui_spinner_set_active(ctrl->slider_spin, false, UI_COL_BRIGHT);
        ui_set_label_text(ctrl->slider_icon, glyph);
        lv_obj_set_style_text_color(ctrl->slider_icon, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_hidden(ctrl->slider_icon, false);
        set_border(ctrl->slider_box, 0, 0, 0);
    }
}

static void update_swatches(ui_sheet_controls_t *ctrl, const ui_sheet_t *s, float sc) {
    int32_t bw = ui_S(sc, 3.0f);
    if (bw < 2) bw = 2;

    for (int32_t i = 0; i < ctrl->swatch_count; i++) {
        swatch_slot_t *sl = &ctrl->swatches[i];
        ui_rgb_t col = (s->swatches && i < s->swatch_count) ? s->swatches[i] : sl->color;
        sl->color = col;
        lv_obj_set_style_bg_color(sl->dot, ui_color(col), 0);

        bool busy = (s->swatch_action == UI_ACTION_BUSY && s->swatch_target == i);
        ui_rgb_t spin_col = swatch_spinner_color(col);
        lv_obj_set_style_arc_color(sl->spin, ui_color(spin_col), LV_PART_MAIN);
        ui_spinner_set_active(sl->spin, busy, spin_col);

        if (s->swatch_action == UI_ACTION_ERROR && s->swatch_target == i) {
            set_border(sl->dot, bw, UI_COL_BAD, LV_OPA_COVER);
        } else if (i == s->swatch) {
            set_border(sl->dot, bw, UI_COL_BRIGHT, LV_OPA_COVER);
        } else {
            set_border(sl->dot, 0, 0, 0);
        }
    }
}

static void update_presets(ui_sheet_controls_t *ctrl, const ui_sheet_t *s, float sc) {
    int32_t bw = ui_S(sc, 1.0f);
    if (bw < 1) bw = 1;

    for (int32_t i = 0; i < ctrl->preset_count; i++) {
        preset_slot_t *sl = &ctrl->presets[i];
        bool sel = (i == s->preset);
        bool busy = (s->preset_action == UI_ACTION_BUSY && s->preset_target == i);
        bool err = (s->preset_action == UI_ACTION_ERROR && s->preset_target == i);

        if (s->presets && i < s->preset_count) {
            ui_set_label_text(sl->lbl, s->presets[i]);
        }
        if (err) {
            set_bg(sl->pill, UI_COL_BAD, 0x28);
            set_border(sl->pill, bw, UI_COL_BAD, UI_OPA_ERR_BDR);
        } else if (sel) {
            set_bg(sl->pill, s->accent, 64);
            set_border(sl->pill, bw, s->accent, 153);
        } else {
            set_bg(sl->pill, UI_COL_BRIGHT, UI_OPA_WELL);
            set_border(sl->pill, 0, 0, 0);
        }

        int8_t want_mode = sel ? 1 : 0;
        if (sl->press_mode != want_mode) {
            set_press_style(sl->pill, sel);
            sl->press_mode = want_mode;
        }

        if (busy) {
            lv_obj_set_hidden(sl->lbl, true);
            ui_spinner_set_active(sl->spin, true, sel ? s->accent : UI_COL_TEXT);
        } else {
            ui_spinner_set_active(sl->spin, false, UI_COL_TEXT);
            ui_rgb_t tcol = sel ? ui_mix_rgb(s->accent, UI_COL_BRIGHT, 0.4f) : UI_COL_TEXT;
            lv_obj_set_style_text_color(sl->lbl, ui_color(tcol), 0);
            lv_obj_set_hidden(sl->lbl, false);
        }
    }
}

static void update_power(ui_sheet_controls_t *ctrl, const ui_sheet_t *s, float sc) {
    bool err = (s->power_action == UI_ACTION_ERROR);
    if (err) {
        set_bg(ctrl->power_btn, UI_COL_BAD, 0x28);
    } else {
        set_bg(ctrl->power_btn, s->on ? s->accent : UI_COL_BRIGHT,
               s->on ? LV_OPA_COVER : UI_OPA_LINE);
    }

    int8_t want_mode = (!err && s->on) ? 1 : 0;
    if (ctrl->power_press_mode != want_mode) {
        set_press_style(ctrl->power_btn, !err && s->on);
        ctrl->power_press_mode = want_mode;
    }

    ui_rgb_t fg = s->on ? UI_COL_ON_ACCENT : UI_COL_TEXT;
    if (s->power_action == UI_ACTION_BUSY) {
        lv_obj_set_hidden(ctrl->power_icon, true);
        lv_obj_set_style_arc_color(ctrl->power_spin, ui_color(fg), LV_PART_MAIN);
        ui_spinner_set_active(ctrl->power_spin, true, fg);
        set_border(ctrl->power_btn, 0, 0, 0);
    } else if (err) {
        ui_spinner_set_active(ctrl->power_spin, false, fg);
        ui_set_label_text(ctrl->power_icon, UI_MDI_ERROR);
        lv_obj_set_style_text_color(ctrl->power_icon, ui_color(ui_error_text_color()), 0);
        lv_obj_set_hidden(ctrl->power_icon, false);
        int32_t bw = ui_S(sc, 2.0f);
        set_border(ctrl->power_btn, bw < 1 ? 1 : bw, UI_COL_BAD, LV_OPA_COVER);
    } else {
        ui_spinner_set_active(ctrl->power_spin, false, fg);
        ui_set_label_text(ctrl->power_icon, MDI_POWER);
        lv_obj_set_style_text_color(ctrl->power_icon, ui_color(fg), 0);
        lv_obj_set_hidden(ctrl->power_icon, false);
        set_border(ctrl->power_btn, 0, 0, 0);
    }
}

void ui_sheet_controls_update(ui_sheet_controls_t *ctrl, const ui_sheet_t *s) {
    if (!ctrl || !s) return;
    float sc = ui_scale();
    if (ctrl->slider_box) update_slider(ctrl, s, sc);
    if (ctrl->swatch_count > 0) update_swatches(ctrl, s, sc);
    if (ctrl->preset_count > 0) update_presets(ctrl, s, sc);
    if (ctrl->power_btn) update_power(ctrl, s, sc);
}

bool ui_sheet_controls_is_pressing(const ui_sheet_controls_t *ctrl) {
    return ctrl && ctrl->slider_box && ctrl->slider_pressing;
}

void ui_sheet_controls_stop_anims(ui_sheet_controls_t *ctrl) {
    if (!ctrl) return;
    ui_spinner_set_active(ctrl->slider_spin, false, 0);
    for (int32_t i = 0; i < ctrl->swatch_count; i++) {
        ui_spinner_set_active(ctrl->swatches[i].spin, false, 0);
    }
    for (int32_t i = 0; i < ctrl->preset_count; i++) {
        ui_spinner_set_active(ctrl->presets[i].spin, false, 0);
    }
    ui_spinner_set_active(ctrl->power_spin, false, 0);
}

void ui_sheet_controls_free(ui_sheet_controls_t *ctrl) {
    if (!ctrl) return;
    free(ctrl->swatches);
    free(ctrl->presets);
    free(ctrl);
}
