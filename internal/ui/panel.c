#include "ui_internal.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static struct {
    bool initialized;
    lv_display_t *disp;
    lv_obj_t *scr;
    int width;
    int height;

    lv_obj_t *title_lbl;
    lv_obj_t *dots_row;
    int dots_count;
    lv_obj_t *status_pill;
    lv_obj_t *status_lbl;
    lv_obj_t *fallback_msg_box;
    lv_obj_t *fallback_msg_lbl;
    lv_obj_t *pager;
    lv_obj_t *sheet_obj;
    lv_obj_t *volume_hud;

    ui_page_slot_t **pages;
    int page_count;
    int current_page;
    bool stats_enabled;
    bool stats_shown;
    lv_obj_t *stats_container;
    lv_obj_t *stats_page;
    bool suppress_scroll_ev;

    bool audio_enabled;
    int audio_volume;
    bool audio_night_muted;

    char status[128];
    char message[256];

    bool sheet_open;
    ui_sheet_kind_t sheet_kind;

    bool lively;
    bool resting;
    lv_timer_t *motion_timer;
} g_app;

static const lv_style_prop_t g_dot_trans_props[] = {
    LV_STYLE_WIDTH,
    LV_STYLE_BG_COLOR,
    0,
};
static lv_style_transition_dsc_t g_dot_trans;

static void update_motion_timer(void) {
    if (!g_app.motion_timer) {
        return;
    }
    bool page_moving = (g_app.current_page >= 0 && g_app.current_page < g_app.page_count &&
                        ui_page_slot_moving(g_app.pages[g_app.current_page]));
    bool weather_sheet = g_app.sheet_open && g_app.sheet_kind == UI_SHEET_WEATHER;
    bool should_run = !g_app.resting && !g_app.stats_shown && (page_moving || weather_sheet);

    lv_timer_set_period(g_app.motion_timer, g_app.lively ? 33u : 200u);
    if (should_run) {
        lv_timer_resume(g_app.motion_timer);
    } else {
        lv_timer_pause(g_app.motion_timer);
    }
}

static void motion_timer_cb(lv_timer_t *timer) {
    (void)timer;
    ui_motion_advance(g_app.lively ? 0.033f : 0.2f);
    if (g_app.sheet_open && g_app.sheet_kind == UI_SHEET_WEATHER && g_app.sheet_obj) {
        ui_sheet_tick_motion(g_app.sheet_obj, ui_motion_t());
    }
}

static int total_pages(void) {
    return g_app.page_count + (g_app.stats_enabled ? 1 : 0);
}

static void update_strip(void) {
    float sc = ui_scale();
    int total = total_pages();

    if (g_app.current_page >= 0 && g_app.current_page < g_app.page_count) {
        ui_set_label_text(g_app.title_lbl, ui_page_slot_title(g_app.pages[g_app.current_page]));
    } else if (g_app.stats_enabled && g_app.current_page == g_app.page_count) {
        ui_set_label_text(g_app.title_lbl, "Stats");
    } else {
        ui_set_label_text(g_app.title_lbl, "");
    }

    int32_t dh = ui_S(sc, 8.0f);
    if (total != g_app.dots_count) {
        lv_obj_clean(g_app.dots_row);
        int32_t active_w = ui_S(sc, 24.0f);
        for (int i = 0; i < total; i++) {
            bool active = (i == g_app.current_page);
            lv_obj_t *dot = lv_obj_create(g_app.dots_row);
            lv_obj_remove_style_all(dot);
            lv_obj_set_height(dot, dh);
            lv_obj_set_style_width(dot, dh, 0);
            lv_obj_set_style_width(dot, active_w, LV_STATE_CHECKED);
            lv_obj_set_style_radius(dot, dh / 2, 0);
            lv_obj_set_style_bg_color(dot, ui_color(UI_COL_DOT), 0);
            lv_obj_set_style_bg_color(dot, ui_color(UI_COL_BRIGHT), LV_STATE_CHECKED);
            lv_obj_set_style_bg_opa(dot, LV_OPA_COVER, 0);
            if (active) {
                lv_obj_add_state(dot, LV_STATE_CHECKED);
            }
            lv_obj_set_style_transition(dot, &g_dot_trans, 0);
        }
        g_app.dots_count = total;
    } else {
        for (int i = 0; i < total; i++) {
            lv_obj_t *dot = lv_obj_get_child(g_app.dots_row, i);
            if (!dot) {
                continue;
            }
            bool active = (i == g_app.current_page);
            if (lv_obj_has_state(dot, LV_STATE_CHECKED) != active) {
                lv_obj_set_state(dot, LV_STATE_CHECKED, active);
            }
        }
    }
}

static void update_fallback_message(void) {
    if (!g_app.fallback_msg_box || !g_app.fallback_msg_lbl) {
        return;
    }
    bool show = (g_app.page_count == 0 && g_app.message[0] != '\0');
    if (show) {
        ui_set_label_text(g_app.fallback_msg_lbl, g_app.message);
    }
    lv_obj_set_hidden(g_app.fallback_msg_box, !show);
}

static void set_stats_shown(bool shown) {
    if (g_app.stats_shown == shown) {
        return;
    }
    g_app.stats_shown = shown;
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = UI_EVENT_STATS_SHOWN_CHANGED;
    ev.shown = shown;
    ui_push_event(&ev);
    update_motion_timer();
}

static void scroll_pager_to(int page, bool anim) {
    if (!g_app.pager) {
        return;
    }
    g_app.suppress_scroll_ev = true;
    lv_obj_scroll_to_x(g_app.pager, page * g_app.width, anim ? LV_ANIM_ON : LV_ANIM_OFF);
    g_app.suppress_scroll_ev = false;
}

static void pager_scroll_end_cb(lv_event_t *e) {
    (void)e;
    if (g_app.suppress_scroll_ev || g_app.width <= 0) {
        return;
    }
    int total = total_pages();
    if (total <= 0) {
        return;
    }
    int32_t sx = lv_obj_get_scroll_x(g_app.pager);
    int page = (sx + g_app.width / 2) / g_app.width;
    if (page < 0) page = 0;
    if (page >= total) page = total - 1;
    if (page != g_app.current_page) {
        g_app.current_page = page;
        update_strip();
        set_stats_shown(g_app.stats_enabled && page == g_app.page_count);
        update_motion_timer();
        ui_event_t ev;
        memset(&ev, 0, sizeof(ev));
        ev.kind = UI_EVENT_PAGE_CHANGED;
        ev.page = page;
        ui_push_event(&ev);
    }
}

static void screen_pressed_cb(lv_event_t *e) {
    (void)e;
    ui_push_simple(UI_EVENT_TOUCHED);
}

static void free_all_pages(void) {
    for (int i = 0; i < g_app.page_count; i++) {
        ui_page_slot_destroy(g_app.pages[i]);
    }
    free(g_app.pages);
    g_app.pages = NULL;
    g_app.page_count = 0;
    g_app.stats_container = NULL;
    g_app.stats_page = NULL;
    if (g_app.pager) {
        lv_obj_clean(g_app.pager);
    }
}

static void create_stats_slot(void) {
    if (!g_app.stats_enabled || g_app.stats_container || !g_app.pager) {
        return;
    }
    int32_t pager_h = g_app.height - ui_S(ui_scale(), UI_STRIP_LOGICAL);
    g_app.stats_container = lv_obj_create(g_app.pager);
    lv_obj_remove_style_all(g_app.stats_container);
    lv_obj_set_size(g_app.stats_container, g_app.width, pager_h);
    lv_obj_set_scroll_dir(g_app.stats_container, LV_DIR_VER);
    lv_obj_set_scrollbar_mode(g_app.stats_container, LV_SCROLLBAR_MODE_OFF);
    lv_obj_set_scroll_chain_hor(g_app.stats_container, true);
    g_app.stats_page = ui_stats_page_create(g_app.stats_container, g_app.width);
    if (g_app.audio_enabled) {
        ui_stats_page_set_audio(g_app.stats_page, true, g_app.audio_volume, g_app.audio_night_muted);
    }
}

int hapanel_ui_init(int width, int height, float scale,
                    const uint8_t *inter, size_t inter_len,
                    const uint8_t *icons, size_t icons_len,
                    int wake_fd) {
    if (g_app.initialized) {
        hapanel_ui_destroy();
    }
    memset(&g_app, 0, sizeof(g_app));
    ui_events_reset();
    g_app.width = width;
    g_app.height = height;
    g_app.stats_enabled = true;
    g_app.lively = true;

    lv_init();
    lv_freetype_init(512);

    g_app.disp = ui_backend_init(width, height, wake_fd);
    if (!g_app.disp) {
        lv_deinit();
        return -1;
    }
    int32_t disp_w = lv_display_get_horizontal_resolution(g_app.disp);
    int32_t disp_h = lv_display_get_vertical_resolution(g_app.disp);
    if (disp_w > 0) {
        width = disp_w;
    }
    if (disp_h > 0) {
        height = disp_h;
    }
    g_app.width = width;
    g_app.height = height;
    if (ui_theme_init(scale, inter, inter_len, icons, icons_len) != 0) {
        ui_backend_destroy();
        lv_deinit();
        return -2;
    }

    float sc = ui_scale();
    int32_t scroll_limit = ui_S(sc, 12.0f);
    if (scroll_limit < 10) scroll_limit = 10;
    if (scroll_limit > 48) scroll_limit = 48;
    for (lv_indev_t *indev = lv_indev_get_next(NULL); indev; indev = lv_indev_get_next(indev)) {
        if (lv_indev_get_type(indev) == LV_INDEV_TYPE_POINTER) {
            lv_indev_set_scroll_limit(indev, (uint8_t)scroll_limit);
            lv_indev_set_scroll_throw(indev, 14);
        }
    }

    lv_style_transition_dsc_init(&g_dot_trans, g_dot_trans_props,
                                 lv_anim_path_ease_out, 160, 0, NULL);

    const ui_fonts_t *f = ui_fonts();
    int32_t strip_h = ui_S(sc, UI_STRIP_LOGICAL);
    int32_t margin = ui_S(sc, UI_MARGIN_LOGICAL);

    g_app.scr = lv_screen_active();
    lv_obj_remove_style_all(g_app.scr);
    lv_obj_set_size(g_app.scr, width, height);
    lv_obj_update_layout(g_app.scr);
    lv_obj_set_style_bg_color(g_app.scr, ui_color(UI_COL_BACKGROUND), 0);
    lv_obj_set_style_bg_opa(g_app.scr, LV_OPA_COVER, 0);
    lv_obj_set_scrollable(g_app.scr, false);
    ui_attach_backdrop(g_app.scr);
    lv_obj_add_event_cb(g_app.scr, screen_pressed_cb, LV_EVENT_PRESSED, NULL);

    g_app.pager = lv_obj_create(g_app.scr);
    lv_obj_remove_style_all(g_app.pager);
    lv_obj_set_pos(g_app.pager, 0, strip_h);
    lv_obj_set_size(g_app.pager, width, height - strip_h);
    lv_obj_set_layout(g_app.pager, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(g_app.pager, LV_FLEX_FLOW_ROW);
    lv_obj_set_scroll_dir(g_app.pager, LV_DIR_HOR);
    /* LVGL v9.6.0 init_scroll_limits omits ±1 on X for SNAP_START, bypassing scroll_one;
     * SNAP_CENTER aligns identically on full-width pages and enforces ±1 page per swipe. */
    lv_obj_set_scroll_snap_x(g_app.pager, LV_SCROLL_SNAP_CENTER);
    lv_obj_set_scrollbar_mode(g_app.pager, LV_SCROLLBAR_MODE_OFF);
    lv_obj_set_scroll_one(g_app.pager, true);
    lv_obj_set_style_anim_duration(g_app.pager, 220, 0);
    lv_obj_add_event_cb(g_app.pager, pager_scroll_end_cb, LV_EVENT_SCROLL_END, NULL);

    g_app.title_lbl = ui_make_label(g_app.scr, "", f->body_sb, UI_COL_MUTED);
    lv_obj_set_pos(g_app.title_lbl, margin + ui_S(sc, 6.0f), ui_S(sc, 8.0f));
    lv_obj_set_width(g_app.title_lbl, (int32_t)((float)width * 0.35f));
    lv_label_set_long_mode(g_app.title_lbl, LV_LABEL_LONG_MODE_DOTS);

    g_app.dots_row = lv_obj_create(g_app.scr);
    lv_obj_remove_style_all(g_app.dots_row);
    lv_obj_set_size(g_app.dots_row, LV_SIZE_CONTENT, strip_h);
    lv_obj_align(g_app.dots_row, LV_ALIGN_TOP_RIGHT, -(margin + ui_S(sc, 6.0f)), 0);
    lv_obj_set_layout(g_app.dots_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(g_app.dots_row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(g_app.dots_row, LV_FLEX_ALIGN_END, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(g_app.dots_row, ui_S(sc, 8.0f), 0);
    lv_obj_set_scrollable(g_app.dots_row, false);

    g_app.status_pill = lv_obj_create(g_app.scr);
    lv_obj_remove_style_all(g_app.status_pill);
    lv_obj_set_size(g_app.status_pill, LV_SIZE_CONTENT, ui_S(sc, 30.0f));
    lv_obj_align(g_app.status_pill, LV_ALIGN_TOP_MID, 0, strip_h + ui_S(sc, 4.0f));
    lv_obj_set_style_radius(g_app.status_pill, ui_S(sc, 15.0f), 0);
    lv_obj_set_style_bg_color(g_app.status_pill, ui_color(UI_COL_WARN_SURFACE), 0);
    lv_obj_set_style_bg_opa(g_app.status_pill, LV_OPA_COVER, 0);
    lv_obj_set_style_border_color(g_app.status_pill, ui_color(UI_COL_WARN), 0);
    lv_obj_set_style_border_opa(g_app.status_pill, 102, 0);
    lv_obj_set_style_border_width(g_app.status_pill, (int32_t)fmaxf(1.0f, sc), 0);
    lv_obj_set_style_pad_hor(g_app.status_pill, ui_S(sc, 12.0f), 0);
    lv_obj_set_layout(g_app.status_pill, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(g_app.status_pill, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(g_app.status_pill, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(g_app.status_pill, ui_S(sc, 6.0f), 0);
    lv_obj_set_scrollable(g_app.status_pill, false);
    ui_make_label(g_app.status_pill, UI_MDI_ALERT, f->ico_15, UI_COL_WARN);
    g_app.status_lbl = ui_make_label(g_app.status_pill, "", f->label_sb, UI_COL_WARN);
    lv_obj_set_hidden(g_app.status_pill, true);

    g_app.fallback_msg_box = ui_make_card(g_app.scr, width - 2 * margin, LV_SIZE_CONTENT);
    lv_obj_align(g_app.fallback_msg_box, LV_ALIGN_TOP_MID, 0, strip_h + ui_S(sc, 42.0f));
    lv_obj_set_style_pad_all(g_app.fallback_msg_box, ui_S(sc, 14.0f), 0);
    g_app.fallback_msg_lbl = ui_make_label(g_app.fallback_msg_box, "", f->body, UI_COL_MUTED);
    lv_obj_set_width(g_app.fallback_msg_lbl, width - 2 * margin - ui_S(sc, 28.0f));
    lv_label_set_long_mode(g_app.fallback_msg_lbl, LV_LABEL_LONG_MODE_WRAP);
    lv_obj_set_hidden(g_app.fallback_msg_box, true);

    g_app.sheet_obj = ui_sheet_create(g_app.scr);
    if (g_app.sheet_obj) {
        lv_obj_set_hidden(g_app.sheet_obj, true);
    }
    g_app.volume_hud = ui_volume_hud_create(lv_layer_top());

    g_app.motion_timer = lv_timer_create(motion_timer_cb, 33u, NULL);
    lv_timer_pause(g_app.motion_timer);

    g_app.initialized = true;
    return 0;
}

void hapanel_ui_size(int *width, int *height) {
    if (width) {
        *width = g_app.width;
    }
    if (height) {
        *height = g_app.height;
    }
}

void hapanel_ui_destroy(void) {
    if (!g_app.initialized) {
        return;
    }
    if (g_app.motion_timer) {
        lv_timer_delete(g_app.motion_timer);
        g_app.motion_timer = NULL;
    }
    free_all_pages();
    if (g_app.volume_hud) {
        lv_anim_delete(g_app.volume_hud, NULL);
        lv_obj_delete(g_app.volume_hud);
        g_app.volume_hud = NULL;
    }
    if (g_app.scr) {
        lv_obj_clean(g_app.scr);
    }
    ui_theme_destroy();
    ui_backend_destroy();
    lv_deinit();
    ui_events_reset();
    memset(&g_app, 0, sizeof(g_app));
}

void hapanel_ui_set_layout(const ui_layout_t *layout) {
    if (!g_app.initialized || !layout) {
        return;
    }
    free_all_pages();

    int32_t pager_h = g_app.height - ui_S(ui_scale(), UI_STRIP_LOGICAL);
    g_app.page_count = layout->page_count > 0 ? layout->page_count : 0;
    if (g_app.page_count > 0) {
        g_app.pages = (ui_page_slot_t **)calloc((size_t)g_app.page_count, sizeof(ui_page_slot_t *));
    }
    for (int i = 0; i < g_app.page_count; i++) {
        const char *title = layout->pages ? layout->pages[i].title : "";
        bool moving = layout->pages ? layout->pages[i].moving : false;
        g_app.pages[i] = ui_page_slot_create(g_app.pager, g_app.width, pager_h, title, moving);
        if (layout->pages && layout->pages[i].section_count > 0) {
            ui_page_slot_update(g_app.pages[i], i, g_app.width, &layout->pages[i], g_app.status, g_app.message);
        }
    }
    create_stats_slot();
    hapanel_ui_keep_page(total_pages());
    update_fallback_message();
}

void hapanel_ui_update_page(int page, const ui_page_t *p) {
    if (!g_app.initialized || !p || page < 0 || page >= g_app.page_count) {
        return;
    }
    ui_page_slot_update(g_app.pages[page], page, g_app.width, p, g_app.status, g_app.message);
    if (page == g_app.current_page) {
        update_strip();
        update_motion_timer();
    }
}

void hapanel_ui_evict_page(int page) {
    if (g_app.initialized && page >= 0 && page < g_app.page_count) {
        ui_page_slot_evict(g_app.pages[page]);
    }
}

void hapanel_ui_set_page_moving(int page, bool moving) {
    if (!g_app.initialized || page < 0 || page >= g_app.page_count) {
        return;
    }
    ui_page_slot_set_moving(g_app.pages[page], moving);
    if (page == g_app.current_page) {
        update_motion_timer();
    }
}

void hapanel_ui_show_page(int page) {
    if (!g_app.initialized) {
        return;
    }
    int total = total_pages();
    if (total <= 0) {
        g_app.current_page = 0;
        update_strip();
        return;
    }
    if (page < 0) page = 0;
    if (page >= total) page = total - 1;
    g_app.current_page = page;
    scroll_pager_to(page, false);
    update_strip();
    set_stats_shown(g_app.stats_enabled && page == g_app.page_count);
    update_motion_timer();
}

void hapanel_ui_keep_page(int count) {
    if (!g_app.initialized) {
        return;
    }
    int total = count > 0 ? count : total_pages();
    if (total <= 0) {
        g_app.current_page = 0;
    } else if (g_app.current_page >= total) {
        g_app.current_page = total - 1;
    }
    scroll_pager_to(g_app.current_page, false);
    update_strip();
    set_stats_shown(g_app.stats_enabled && g_app.current_page == g_app.page_count);
    update_motion_timer();
}

void hapanel_ui_set_status(const char *status, const char *message) {
    if (!g_app.initialized) {
        return;
    }
    snprintf(g_app.status, sizeof(g_app.status), "%s", ui_str(status));
    snprintf(g_app.message, sizeof(g_app.message), "%s", ui_str(message));
    bool has_status = g_app.status[0] != '\0';
    if (has_status) {
        ui_set_label_text(g_app.status_lbl, g_app.status);
    }
    lv_obj_set_hidden(g_app.status_pill, !has_status);
    ui_volume_hud_set_status_offset(g_app.volume_hud, has_status);
    for (int i = 0; i < g_app.page_count; i++) {
        ui_page_slot_apply_status(g_app.pages[i], g_app.status, g_app.message);
    }
    update_fallback_message();
}

void hapanel_ui_set_backdrop(const ui_backdrop_t *b) {
    if (g_app.initialized && b) {
        ui_backdrop_update(g_app.scr, b);
    }
}

void hapanel_ui_set_clock(int hour, int minute, int second) {
    if (g_app.initialized) {
        ui_clock_set_all(hour, minute, second);
    }
}

void hapanel_ui_set_stats_enabled(bool enabled) {
    if (!g_app.initialized || g_app.stats_enabled == enabled) {
        return;
    }
    g_app.stats_enabled = enabled;
    if (enabled) {
        create_stats_slot();
    } else if (g_app.stats_container) {
        lv_obj_delete(g_app.stats_container);
        g_app.stats_container = NULL;
        g_app.stats_page = NULL;
    }
    hapanel_ui_keep_page(total_pages());
}

void hapanel_ui_set_stats(const ui_stat_tile_t *tiles, int count) {
    if (g_app.initialized && g_app.stats_page) {
        ui_stats_page_update(g_app.stats_page, tiles, count);
    }
}

void hapanel_ui_set_sheet(bool open, const ui_sheet_t *sheet) {
    if (!g_app.initialized || !g_app.sheet_obj) {
        return;
    }
    g_app.sheet_open = open;
    if (open && sheet) {
        g_app.sheet_kind = sheet->kind;
        lv_obj_set_hidden(g_app.sheet_obj, false);
        lv_obj_move_foreground(g_app.sheet_obj);
    } else {
        lv_obj_set_hidden(g_app.sheet_obj, true);
    }
    ui_sheet_update(g_app.sheet_obj, open, sheet);
    update_motion_timer();
}

void hapanel_ui_set_motion(bool lively, bool resting) {
    if (!g_app.initialized) {
        return;
    }
    g_app.lively = lively;
    g_app.resting = resting;
    update_motion_timer();
}

void hapanel_ui_set_audio_volume(bool enabled, int volume, bool night_muted) {
    if (!g_app.initialized) {
        return;
    }
    g_app.audio_enabled = enabled;
    g_app.audio_volume = volume;
    g_app.audio_night_muted = night_muted;
    if (g_app.stats_page) {
        ui_stats_page_set_audio(g_app.stats_page, enabled, volume, night_muted);
    }
}

void hapanel_ui_set_volume_hud(bool visible, int volume, bool night_muted) {
    if (g_app.initialized && g_app.volume_hud) {
        ui_volume_hud_set(g_app.volume_hud, visible, volume, night_muted);
    }
}

uint32_t hapanel_ui_step(void) {
    return g_app.initialized ? lv_timer_handler() : 1000u;
}

uint32_t hapanel_ui_running_anims(void) {
    return g_app.initialized ? (uint32_t)lv_anim_count_running() : 0u;
}

int hapanel_ui_wait(int timeout_ms) {
    return g_app.initialized ? ui_backend_wait(timeout_ms) : 1;
}

void hapanel_ui_wake(void) {
    if (g_app.initialized) {
        ui_backend_wake();
    }
}
