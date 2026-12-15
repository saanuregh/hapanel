#ifndef HAPANEL_UI_H
#define HAPANEL_UI_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef uint32_t ui_rgb_t; /* 0xRRGGBB */

typedef enum {
    UI_EVENT_TAP = 0,
    UI_EVENT_HOLD = 1,
    UI_EVENT_HOLD_ENTITY = 2,
    UI_EVENT_CARD_ACTION = 3,
    UI_EVENT_PAGE_CHANGED = 4,
    UI_EVENT_SHEET_CLOSED = 5,
    UI_EVENT_SHEET_TOGGLE = 6,
    UI_EVENT_SHEET_LEVEL = 7,
    UI_EVENT_SHEET_PRESET = 8,
    UI_EVENT_SHEET_SWATCH = 9,
    UI_EVENT_STATS_SHOWN_CHANGED = 10,
    UI_EVENT_TOUCHED = 11,
    UI_EVENT_VOLUME_SET = 12,
    UI_EVENT_VOLUME_STEP = 13,
    UI_EVENT_VOLUME_TOGGLE_MUTE = 14,
} ui_event_kind_t;

typedef struct {
    ui_event_kind_t kind;
    int32_t page;
    int32_t section;
    int32_t card;
    int32_t index;
    float level;
    bool shown;
    char name[96];
    char value[128];
} ui_event_t;

typedef enum {
    UI_CARD_TILE = 0,
    UI_CARD_GROUP = 1,
    UI_CARD_WEATHER = 2,
    UI_CARD_DISTRIBUTION = 3,
    UI_CARD_CLOCK = 4,
    UI_CARD_MEDIA = 5,
    UI_CARD_CALENDAR = 6,
    UI_CARD_TODO = 7,
} ui_card_kind_t;

typedef enum {
    UI_SCENE_CLEAR = 0,
    UI_SCENE_PARTLY_CLOUDY = 1,
    UI_SCENE_CLOUDY = 2,
    UI_SCENE_FOG = 3,
    UI_SCENE_RAIN = 4,
    UI_SCENE_POURING = 5,
    UI_SCENE_SNOW = 6,
    UI_SCENE_LIGHTNING = 7,
    UI_SCENE_WINDY = 8,
} ui_weather_scene_t;

typedef enum {
    UI_CLOCK_SMALL = 0,
    UI_CLOCK_MEDIUM = 1,
    UI_CLOCK_LARGE = 2,
} ui_clock_size_t;

typedef enum {
    UI_TICKS_NONE = 0,
    UI_TICKS_QUARTER = 1,
    UI_TICKS_HOUR = 2,
    UI_TICKS_MINUTE = 3,
} ui_clock_ticks_t;

typedef enum {
    UI_STAT_PLAIN = 0,
    UI_STAT_GOOD = 1,
    UI_STAT_WARN = 2,
    UI_STAT_BAD = 3,
} ui_stat_tone_t;

typedef enum {
    UI_SHEET_LIGHT = 0,
    UI_SHEET_FAN = 1,
    UI_SHEET_SWITCH = 2,
    UI_SHEET_HISTORY = 3,
    UI_SHEET_WEATHER = 4,
} ui_sheet_kind_t;

typedef enum {
    UI_ACTION_NONE = 0,
    UI_ACTION_BUSY = 1,
    UI_ACTION_ERROR = 2,
} ui_action_state_t;

typedef struct {
    float c1x, c1y;
    float c2x, c2y;
    float x, y;
} ui_cubic_seg_t;

typedef struct {
    float start_x;
    float start_y;
    const ui_cubic_seg_t *segs;
    int32_t seg_count;
} ui_curve_t;

typedef struct {
    float x;
    float y;
    const char *text;
} ui_graph_label_t;

typedef struct {
    int32_t card;
    const char *name;
    const char *value;
    const char *unit;
    const char *icon;
    ui_rgb_t accent;
    bool on;
    bool available;
    bool tappable;
    float level;
    float spin;
    const char *badge;
    ui_rgb_t badge_color;
    bool lamp;
    bool vertical;
    ui_curve_t graph;
    bool has_graph;
    ui_action_state_t action;
    const char *action_msg;
} ui_tile_t;

typedef struct {
    const char *title;
    ui_tile_t header;
    bool has_header;
    ui_tile_t headline;
    bool has_headline;
    bool stat_graphs;
    const ui_tile_t *toggles;
    int32_t toggle_count;
    const ui_tile_t *stats;
    int32_t stat_count;
} ui_group_t;

typedef struct {
    const char *condition;
    const char *icon;
    ui_rgb_t icon_color;
    const char *temperature;
    const char *unit;
    const char *detail;
    ui_weather_scene_t scene;
    bool night;
    ui_rgb_t sky_top;
    ui_rgb_t sky_bottom;
    const char *rain;
    ui_curve_t curve;
    bool has_curve;
    const ui_graph_label_t *curve_labels;
    int32_t curve_label_count;
    const ui_graph_label_t *hours;
    int32_t hour_count;
} ui_weather_t;

typedef struct {
    const char *title;
    bool analog;
    ui_clock_size_t size;
    bool seconds;
    bool twelve_hour;
    bool background;
    const char *date;
    ui_clock_ticks_t ticks;
    bool border;
} ui_clock_t;

typedef struct {
    const char *entity;
    const char *name;
    const char *value;
    const char *share;
    float start;
    float fraction;
    ui_rgb_t color;
} ui_segment_t;

typedef struct {
    const ui_segment_t *segments;
    int32_t segment_count;
} ui_dist_t;

typedef struct {
    const char *name;
    const char *title;
    const char *artist;
    bool active;
    bool playing;
    const char *state;
    bool has_art;
    uint64_t art_gen;
    int32_t art_width;
    int32_t art_height;
    const uint8_t *art_bgra;
    int32_t art_len;
    ui_rgb_t tint;
    float position;
    ui_action_state_t prev_action;
    ui_action_state_t play_action;
    ui_action_state_t next_action;
} ui_media_t;

typedef struct {
    const char *number;
    bool in_month;
    bool today;
    bool selected;
    const ui_rgb_t *dots;
    int32_t dot_count;
} ui_day_cell_t;

typedef struct {
    const char *summary;
    const char *detail;
    ui_rgb_t color;
} ui_event_row_t;

typedef struct {
    const char *month;
    const ui_day_cell_t *days;
    int32_t day_count;
    const char *heading;
    const ui_event_row_t *events;
    int32_t event_count;
    const ui_event_row_t *upcoming;
    int32_t upcoming_count;
} ui_calendar_t;

typedef struct {
    const char *uid;
    const char *summary;
    const char *due;
    bool late;
    bool ticked;
    ui_action_state_t action;
} ui_todo_row_t;

typedef struct {
    const char *title;
    const char *open_count;
    const ui_todo_row_t *items;
    int32_t item_count;
} ui_todo_t;

typedef struct {
    ui_card_kind_t kind;
    int32_t card;
    float span;
    float start;
    ui_tile_t tile;
    ui_group_t group;
    ui_weather_t weather;
    ui_dist_t dist;
    ui_clock_t clock;
    ui_media_t media;
    ui_calendar_t calendar;
    ui_todo_t todo;
} ui_card_t;

typedef struct {
    const ui_card_t *cells;
    int32_t cell_count;
} ui_row_t;

typedef struct {
    const char *title;
    bool large_title;
    const char *subtitle;
    const ui_row_t *rows;
    int32_t row_count;
} ui_section_t;

typedef struct {
    const char *title;
    const ui_section_t *sections;
    int32_t section_count;
    bool moving;
} ui_page_t;

typedef struct {
    const ui_page_t *pages;
    int32_t page_count;
} ui_layout_t;

typedef struct {
    ui_rgb_t top;
    ui_rgb_t middle;
    ui_rgb_t glow;
    bool night;
} ui_backdrop_t;

typedef struct {
    const char *label;
    const char *value;
    const char *glyph;
    ui_stat_tone_t tone;
} ui_stat_tile_t;

typedef struct {
    const char *label;
    const char *value;
} ui_stat_row_t;

typedef struct {
    const char *time;
    const char *icon;
    ui_rgb_t icon_color;
    const char *temperature;
    float rain_chance;
} ui_hour_t;

typedef struct {
    const char *label;
    const char *icon;
    ui_rgb_t icon_color;
    const char *high;
    const char *low;
    float from;
    float to;
    const char *rain;
    float rain_chance;
} ui_day_t;

typedef struct {
    ui_sheet_kind_t kind;
    const char *name;
    const char *icon;
    ui_rgb_t accent;
    const char *value;
    const char *unit;
    const char *since;
    bool on;
    bool available;
    bool can_toggle;
    float level;
    const char *level_label;
    int32_t level_steps;
    bool loading;
    int32_t preset;
    const char *const *presets;
    int32_t preset_count;
    int32_t swatch;
    const ui_rgb_t *swatches;
    int32_t swatch_count;
    ui_action_state_t power_action;
    ui_action_state_t level_action;
    ui_action_state_t preset_action;
    ui_action_state_t swatch_action;
    int32_t preset_target;
    int32_t swatch_target;
    const char *action_error;
    ui_curve_t graph;
    bool has_graph;
    const char *graph_high;
    const char *graph_low;
    const ui_graph_label_t *graph_times;
    int32_t graph_time_count;
    const ui_segment_t *timeline;
    int32_t timeline_count;
    const ui_stat_row_t *details;
    int32_t detail_count;
    ui_weather_t weather;
    const ui_hour_t *hourly;
    int32_t hourly_count;
    const ui_day_t *daily;
    int32_t daily_count;
} ui_sheet_t;

const char *hapanel_ui_backend_name(void);

int hapanel_ui_init(int width, int height, float scale,
                    const uint8_t *inter, size_t inter_len,
                    const uint8_t *icons, size_t icons_len,
                    int wake_fd);
void hapanel_ui_size(int *width, int *height);
void hapanel_ui_destroy(void);

void hapanel_ui_set_layout(const ui_layout_t *layout);
void hapanel_ui_update_page(int page, const ui_page_t *p);
void hapanel_ui_evict_page(int page);
void hapanel_ui_set_page_moving(int page, bool moving);
void hapanel_ui_show_page(int page);
void hapanel_ui_keep_page(int count);

void hapanel_ui_set_status(const char *status, const char *message);
void hapanel_ui_set_backdrop(const ui_backdrop_t *b);
void hapanel_ui_set_clock(int hour, int minute, int second);
void hapanel_ui_set_stats_enabled(bool enabled);
void hapanel_ui_set_stats(const ui_stat_tile_t *tiles, int count);
void hapanel_ui_set_sheet(bool open, const ui_sheet_t *sheet);
void hapanel_ui_set_motion(bool lively, bool resting);
void hapanel_ui_set_audio_volume(bool enabled, int volume, bool night_muted);
void hapanel_ui_set_volume_hud(bool visible, int volume, bool night_muted);

uint32_t hapanel_ui_step(void);
int hapanel_ui_poll_event(ui_event_t *out);
int hapanel_ui_wait(int timeout_ms);
void hapanel_ui_wake(void);

void hapanel_ui_headless_advance(uint32_t ms);
int hapanel_ui_headless_capture_rgb(uint8_t *out_rgb, size_t out_len);
void hapanel_ui_headless_pointer(int32_t x, int32_t y, bool pressed);
void hapanel_ui_headless_volume_key(int delta);
uint32_t hapanel_ui_running_anims(void);

#endif /* HAPANEL_UI_H */
