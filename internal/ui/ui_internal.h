#ifndef HAPANEL_UI_INTERNAL_H
#define HAPANEL_UI_INTERNAL_H

#include <lvgl/lvgl.h>
#include <math.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "ui.h"

/* Theme colour tokens (dark theme) */
#define UI_COL_BACKGROUND   0x060709u
#define UI_COL_TEXT         0xf3f4f7u
#define UI_COL_MUTED        0xbcc3ceu
#define UI_COL_FAINT        0x5a606du
#define UI_COL_GOOD         0x4cd68au
#define UI_COL_WARN         0xffb547u
#define UI_COL_BAD          0xff5c5cu
#define UI_COL_BRIGHT       0xffffffu
#define UI_COL_PRIMARY      0x03a9f4u
#define UI_COL_ON_ACCENT    0x101114u
#define UI_COL_SHEET        0x14151bu
#define UI_COL_SCRIM        0x000000u
#define UI_COL_WARN_SURFACE 0x2a2214u
#define UI_COL_DOT          0x6b7080u
#define UI_COL_RAIN         0x7cc4ffu
#define UI_COL_RAIN_TEXT    0xa8d8ffu
#define UI_COL_RAIN_BAR     0x5aa9ffu

/* White wash opacities (0..255) */
#define UI_OPA_WASH         0x06
#define UI_OPA_GRID         0x0a
#define UI_OPA_WELL         0x0c
#define UI_OPA_LINE         0x14
#define UI_OPA_BORDER       0x18
#define UI_OPA_CARD         0x1a
#define UI_OPA_PRESSED      0x3a
#define UI_OPA_PRESSED_BDR  0x68
#define UI_OPA_BUSY_BDR     0x36
#define UI_OPA_ERR_BG       0x22
#define UI_OPA_ERR_BDR      0xb0
#define UI_OPA_TRACK        0x26
#define UI_OPA_HANDLE       0x30

/* Logical layout metrics */
#define UI_MARGIN_LOGICAL   12.0f
#define UI_GAP_LOGICAL      8.0f
#define UI_RADIUS_LOGICAL   20.0f
#define UI_STRIP_LOGICAL    36.0f

/* MDI UTF-8 glyphs used by chrome */
#define UI_MDI_ALERT        "\xF3\xB0\x96\xAA" /* U+F05AA wifi-off */
#define UI_MDI_ERROR        "\xF3\xB0\x80\xA8" /* U+F0028 alert-circle */
#define UI_MDI_VOL_HIGH     "\xF3\xB0\x95\xBE" /* U+F057E volume-high */
#define UI_MDI_VOL_MED      "\xF3\xB0\x96\x80" /* U+F0580 volume-medium */
#define UI_MDI_VOL_LOW      "\xF3\xB0\x95\xBF" /* U+F057F volume-low */
#define UI_MDI_VOL_OFF      "\xF3\xB0\x96\x81" /* U+F0581 volume-off */
#define UI_MDI_NIGHT        "\xF3\xB0\x96\x94" /* U+F0594 weather-night */

static inline int ui_clamp_volume(int vol) {
    if (vol < 0) return 0;
    if (vol > 100) return 100;
    return vol;
}

static inline const char *ui_volume_glyph(int vol, bool night_muted) {
    if (night_muted || vol <= 0) {
        return UI_MDI_VOL_OFF;
    }
    if (vol <= 33) {
        return UI_MDI_VOL_LOW;
    }
    if (vol <= 66) {
        return UI_MDI_VOL_MED;
    }
    return UI_MDI_VOL_HIGH;
}

static inline ui_rgb_t ui_volume_icon_color(int vol, bool night_muted) {
    if (night_muted) {
        return UI_COL_WARN;
    }
    return vol > 0 ? UI_COL_BRIGHT : UI_COL_MUTED;
}

/* Scaling helper: logical px -> device px */
static inline int32_t ui_S(float scale, float logical) {
    return (int32_t)lroundf(logical * scale);
}

static inline int32_t ui_hairline_w(float scale) {
    return (int32_t)fmaxf(1.0f, scale * 0.6f);
}

static inline lv_color_t ui_color(ui_rgb_t rgb) {
    return lv_color_hex(rgb & 0x00ffffffu);
}

static inline const char *ui_str(const char *s) {
    return s ? s : "";
}

static inline void *ui_find_event_ctx(lv_obj_t *obj, lv_event_cb_t cb) {
    if (!obj) {
        return NULL;
    }
    uint32_t cnt = lv_obj_get_event_count(obj);
    for (uint32_t i = 0; i < cnt; i++) {
        lv_event_dsc_t *dsc = lv_obj_get_event_dsc(obj, i);
        if (dsc && lv_event_dsc_get_cb(dsc) == cb) {
            return lv_event_dsc_get_user_data(dsc);
        }
    }
    return NULL;
}

/* Fonts & theme (theme.c) */
typedef struct {
    lv_font_t *caption;     /* 12.5px 400 */
    lv_font_t *caption_sb;  /* 12.5px 600 */
    lv_font_t *label;       /* 13.5px 400 */
    lv_font_t *label_sb;    /* 13.5px 600 */
    lv_font_t *body;        /* 16.0px 500 */
    lv_font_t *body_sb;     /* 16.0px 600 */
    lv_font_t *value;       /* 18.0px 500 */
    lv_font_t *value_sb;    /* 18.0px 600 */
    lv_font_t *heading_b;   /* 20.0px 700 */
    lv_font_t *large_sb;    /* 28.0px 600 */
    lv_font_t *display_sb;  /* 46.0px 600 */
    lv_font_t *display_b;   /* 46.0px 700 */

    lv_font_t *ico_15;
    lv_font_t *ico_16;
    lv_font_t *ico_17;
    lv_font_t *ico_20;
    lv_font_t *ico_24;
    lv_font_t *ico_28;
    lv_font_t *ico_38;
    lv_font_t *ico_40;
} ui_fonts_t;

int ui_theme_init(float scale,
                  const uint8_t *inter, size_t inter_len,
                  const uint8_t *icons, size_t icons_len);
void ui_theme_destroy(void);
float ui_scale(void);
const ui_fonts_t *ui_fonts(void);
lv_font_t *ui_font_inter(float logical_px, int weight);
lv_font_t *ui_font_icon(float logical_px);

/* Shared widget helpers (theme.c) */
void ui_set_scrollable(lv_obj_t *obj, bool scrollable);
void ui_set_press_feedback(lv_obj_t *obj);
void ui_set_press_opa_feedback(lv_obj_t *obj);
ui_rgb_t ui_mix_rgb(ui_rgb_t a, ui_rgb_t b, float factor);
ui_rgb_t ui_error_text_color(void);
lv_obj_t *ui_spinner_create(lv_obj_t *parent, int32_t size, int32_t stroke_px);
void ui_spinner_set_active(lv_obj_t *arc, bool active, ui_rgb_t color);
void ui_start_ease_anim(void *var, lv_anim_exec_xcb_t cb,
                        int32_t from, int32_t to, uint32_t ms);
void ui_action_apply_card_border(lv_obj_t *card, ui_action_state_t action,
                                 ui_rgb_t rest_bg, lv_opa_t rest_bg_opa,
                                 ui_rgb_t rest_bdr, lv_opa_t rest_bdr_opa);
lv_obj_t *ui_make_card(lv_obj_t *parent, int32_t w, int32_t h);
lv_obj_t *ui_make_label(lv_obj_t *parent, const char *text, const lv_font_t *font, ui_rgb_t rgb);
void ui_set_label_text(lv_obj_t *label, const char *text);

/* Event ring buffer & global state (panel.c) */
#define UI_EVENT_QUEUE_CAP 64

void ui_push_event(const ui_event_t *ev);
void ui_push_simple(ui_event_kind_t kind);
void ui_push_tap(int page, int section, int card);
void ui_push_hold(int page, int section, int card);
void ui_push_hold_entity(const char *entity);
void ui_push_card_action(int page, int section, int card, const char *name, const char *value);
void ui_push_volume_set(int vol);
void ui_push_volume_step(int delta);
void ui_push_volume_toggle_mute(void);

float ui_motion_t(void);

void ui_clock_current(int *hour, int *minute, int *second);
void ui_clock_register(lv_obj_t *clock_card);
void ui_clock_unregister(lv_obj_t *clock_card);

void ui_events_reset(void);
void ui_motion_advance(float dt);
void ui_clock_set_all(int hour, int minute, int second);

/* Page slot lifecycle & section/card builder (page.c) */
typedef struct ui_page_slot ui_page_slot_t;

ui_page_slot_t *ui_page_slot_create(lv_obj_t *pager, int32_t width, int32_t pager_h,
                                    const char *title, bool moving);
void ui_page_slot_destroy(ui_page_slot_t *slot);
void ui_page_slot_update(ui_page_slot_t *slot, int page_idx, int32_t width,
                         const ui_page_t *p, const char *status, const char *message);
void ui_page_slot_evict(ui_page_slot_t *slot);
void ui_page_slot_apply_status(ui_page_slot_t *slot, const char *status, const char *message);
const char *ui_page_slot_title(const ui_page_slot_t *slot);
bool ui_page_slot_moving(const ui_page_slot_t *slot);
void ui_page_slot_set_moving(ui_page_slot_t *slot, bool moving);

/* Vector painters (vector.c) */
typedef struct {
    ui_rgb_t stroke_a;
    ui_rgb_t stroke_b;
    ui_rgb_t fill_col;
    uint8_t fill_opa;
    float stroke_width_logical;
    bool draw_now_dot;
} ui_curve_style_t;

void ui_attach_backdrop(lv_obj_t *scr);
void ui_backdrop_update(lv_obj_t *scr, const ui_backdrop_t *b);

void ui_attach_weather_sky(lv_obj_t *obj, float radius_logical);
void ui_weather_sky_update(lv_obj_t *obj, ui_weather_scene_t scene, bool night,
                           ui_rgb_t sky_top, ui_rgb_t sky_bottom);

void ui_attach_curve(lv_obj_t *obj, const ui_curve_style_t *style);
void ui_curve_update(lv_obj_t *obj, const ui_curve_t *curve, const ui_curve_style_t *style);

void ui_attach_analog_clock(lv_obj_t *obj);
void ui_analog_clock_update(lv_obj_t *obj, ui_clock_ticks_t ticks, bool border,
                            bool seconds, int hour, int minute, int second);

void ui_attach_tile_glow(lv_obj_t *obj);
void ui_tile_glow_update(lv_obj_t *obj, bool active, ui_rgb_t color, uint8_t opa,
                         bool radial, float cx_frac, float cy_frac, float r_frac,
                         float radius_logical);

/* Backend hooks (backend_drm.c / backend_sdl.c / backend_headless.c) */
lv_display_t *ui_backend_init(int width, int height, int wake_fd);
void ui_backend_destroy(void);
int ui_backend_wait(int timeout_ms);
void ui_backend_wake(void);

/* Card, stats page & sheet builders/updaters (Tasks 8 & 9) */
lv_obj_t *ui_card_tile_create(lv_obj_t *parent, int page, int section, int card,
                              int32_t width, const ui_tile_t *t);
void ui_card_tile_update(lv_obj_t *obj, const ui_tile_t *t);

lv_obj_t *ui_card_group_create(lv_obj_t *parent, int page, int section, int card,
                               int32_t width, const ui_group_t *g);
void ui_card_group_update(lv_obj_t *obj, const ui_group_t *g);

lv_obj_t *ui_card_weather_create(lv_obj_t *parent, int page, int section, int card,
                                 int32_t width, const ui_weather_t *w);
void ui_card_weather_update(lv_obj_t *obj, const ui_weather_t *w);

lv_obj_t *ui_card_clock_create(lv_obj_t *parent, int page, int section, int card,
                               int32_t width, const ui_clock_t *c);
void ui_card_clock_update(lv_obj_t *obj, const ui_clock_t *c);
void ui_card_clock_tick(lv_obj_t *obj, int hour, int minute, int second);

lv_obj_t *ui_card_dist_create(lv_obj_t *parent, int page, int section, int card,
                              int32_t width, const ui_dist_t *d);
void ui_card_dist_update(lv_obj_t *obj, const ui_dist_t *d);

lv_obj_t *ui_card_media_create(lv_obj_t *parent, int page, int section, int card,
                               int32_t width, const ui_media_t *m);
void ui_card_media_update(lv_obj_t *obj, const ui_media_t *m);

lv_obj_t *ui_card_calendar_create(lv_obj_t *parent, int page, int section, int card,
                                  int32_t width, const ui_calendar_t *c);
void ui_card_calendar_update(lv_obj_t *obj, const ui_calendar_t *c);

lv_obj_t *ui_card_todo_create(lv_obj_t *parent, int page, int section, int card,
                              int32_t width, const ui_todo_t *t);
void ui_card_todo_update(lv_obj_t *obj, const ui_todo_t *t);

lv_obj_t *ui_stats_page_create(lv_obj_t *parent, int32_t width);
void ui_stats_page_update(lv_obj_t *obj, const ui_stat_tile_t *tiles, int count);
void ui_stats_page_set_audio(lv_obj_t *obj, bool enabled, int volume, bool night_muted);

lv_obj_t *ui_volume_hud_create(lv_obj_t *parent);
void ui_volume_hud_set(lv_obj_t *hud, bool visible, int volume, bool night_muted);
void ui_volume_hud_set_status_offset(lv_obj_t *hud, bool status_visible);

lv_obj_t *ui_sheet_create(lv_obj_t *parent);
void ui_sheet_update(lv_obj_t *obj, bool open, const ui_sheet_t *s);
void ui_sheet_tick_motion(lv_obj_t *obj, float motion_t);

/* Sheet controls & info builders (sheet_controls.c, sheet_parts.c, sheet_weather.c) */
typedef struct ui_sheet_controls ui_sheet_controls_t;

ui_sheet_controls_t *ui_sheet_controls_build(lv_obj_t *parent, int32_t width,
                                             lv_obj_t *big_val_lbl,
                                             const ui_sheet_t *s);
void ui_sheet_controls_update(ui_sheet_controls_t *ctrl, const ui_sheet_t *s);
bool ui_sheet_controls_is_pressing(const ui_sheet_controls_t *ctrl);
void ui_sheet_controls_stop_anims(ui_sheet_controls_t *ctrl);
void ui_sheet_controls_free(ui_sheet_controls_t *ctrl);

void ui_sheet_build_history(lv_obj_t *parent, int32_t width, const ui_sheet_t *s);
void ui_sheet_build_weather(lv_obj_t *parent, int32_t width, const ui_sheet_t *s,
                            lv_obj_t **out_sky);
void ui_sheet_build_details(lv_obj_t *parent, int32_t width, const ui_sheet_t *s);

#endif /* HAPANEL_UI_INTERNAL_H */
