#define _GNU_SOURCE

#include "ui_internal.h"

#include <errno.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>

typedef struct {
    bool is_icon;
    uint32_t px;
    int32_t weight;
    lv_font_t *font;
} font_cache_entry_t;

static struct {
    bool initialized;
    float scale;
    int inter_fd;
    int icons_fd;
    char inter_path[64];
    char icons_path[64];
    ui_fonts_t fonts;
    font_cache_entry_t *cache;
    int cache_count;
    int cache_cap;
} g_theme = {
    .inter_fd = -1,
    .icons_fd = -1,
};

static const lv_style_prop_t g_press_trans_props[] = {
    LV_STYLE_BG_OPA,
    LV_STYLE_BG_COLOR,
    LV_STYLE_BORDER_OPA,
    LV_STYLE_BORDER_COLOR,
    LV_STYLE_OPA,
    0,
};
static lv_style_transition_dsc_t g_press_in_trans;
static lv_style_transition_dsc_t g_press_out_trans;

static int create_font_memfd(const char *name, const uint8_t *data, size_t len) {
    if (!data || len == 0) {
        return -1;
    }
    int fd = memfd_create(name, MFD_CLOEXEC);
    if (fd < 0) {
        return -1;
    }
    size_t off = 0;
    while (off < len) {
        ssize_t n = write(fd, data + off, len - off);
        if (n < 0) {
            if (errno == EINTR) {
                continue;
            }
            close(fd);
            return -1;
        }
        off += (size_t)n;
    }
    if (lseek(fd, 0, SEEK_SET) < 0) {
        close(fd);
        return -1;
    }
    return fd;
}

static lv_font_t *create_ft_font(const char *path, uint32_t px, int32_t weight) {
    if (px < 8) {
        px = 8;
    }
    lv_font_info_t info;
    lv_freetype_init_font_info(&info);
    info.name = path;
    info.size = px;
    info.render_mode = LV_FREETYPE_FONT_RENDER_MODE_BITMAP;
    info.weight = weight;
    return lv_freetype_font_create_with_info(&info);
}

static lv_font_t *get_cached_font(bool is_icon, float logical_px, int32_t weight) {
    if (!g_theme.initialized) {
        return NULL;
    }
    int32_t scaled = ui_S(g_theme.scale, logical_px);
    uint32_t px = scaled > 8 ? (uint32_t)scaled : 8u;
    if (is_icon) {
        weight = 400;
    }
    for (int i = 0; i < g_theme.cache_count; i++) {
        if (g_theme.cache[i].is_icon == is_icon &&
            g_theme.cache[i].px == px &&
            g_theme.cache[i].weight == weight) {
            return g_theme.cache[i].font;
        }
    }
    const char *path = is_icon ? g_theme.icons_path : g_theme.inter_path;
    lv_font_t *f = create_ft_font(path, px, weight);
    if (!f) {
        return NULL;
    }
    if (g_theme.cache_count >= g_theme.cache_cap) {
        int new_cap = g_theme.cache_cap > 0 ? g_theme.cache_cap * 2 : 32;
        font_cache_entry_t *grown = (font_cache_entry_t *)realloc(
            g_theme.cache, (size_t)new_cap * sizeof(font_cache_entry_t));
        if (!grown) {
            lv_freetype_font_delete(f);
            return NULL;
        }
        g_theme.cache = grown;
        g_theme.cache_cap = new_cap;
    }
    g_theme.cache[g_theme.cache_count++] = (font_cache_entry_t){
        .is_icon = is_icon,
        .px = px,
        .weight = weight,
        .font = f,
    };
    return f;
}

int ui_theme_init(float scale,
                  const uint8_t *inter, size_t inter_len,
                  const uint8_t *icons, size_t icons_len) {
    ui_theme_destroy();

    if (scale <= 0.1f) {
        scale = 1.0f;
    }
    g_theme.scale = scale;

    g_theme.inter_fd = create_font_memfd("hapanel-inter", inter, inter_len);
    if (g_theme.inter_fd < 0) {
        return -1;
    }
    g_theme.icons_fd = create_font_memfd("hapanel-icons", icons, icons_len);
    if (g_theme.icons_fd < 0) {
        close(g_theme.inter_fd);
        g_theme.inter_fd = -1;
        return -2;
    }

    snprintf(g_theme.inter_path, sizeof(g_theme.inter_path), "/proc/self/fd/%d", g_theme.inter_fd);
    snprintf(g_theme.icons_path, sizeof(g_theme.icons_path), "/proc/self/fd/%d", g_theme.icons_fd);
    g_theme.initialized = true;

    ui_fonts_t *f = &g_theme.fonts;
    f->caption    = get_cached_font(false, 12.5f, 400);
    f->caption_sb = get_cached_font(false, 12.5f, 600);
    f->label      = get_cached_font(false, 13.5f, 400);
    f->label_sb   = get_cached_font(false, 13.5f, 600);
    f->body       = get_cached_font(false, 16.0f, 500);
    f->body_sb    = get_cached_font(false, 16.0f, 600);
    f->value      = get_cached_font(false, 18.0f, 500);
    f->value_sb   = get_cached_font(false, 18.0f, 600);
    f->heading_b  = get_cached_font(false, 20.0f, 700);
    f->large_sb   = get_cached_font(false, 28.0f, 600);
    f->display_sb = get_cached_font(false, 46.0f, 600);
    f->display_b  = get_cached_font(false, 46.0f, 700);

    f->ico_15 = get_cached_font(true, 15.0f, 400);
    f->ico_16 = get_cached_font(true, 16.0f, 400);
    f->ico_17 = get_cached_font(true, 17.0f, 400);
    f->ico_20 = get_cached_font(true, 20.0f, 400);
    f->ico_24 = get_cached_font(true, 24.0f, 400);
    f->ico_28 = get_cached_font(true, 28.0f, 400);
    f->ico_38 = get_cached_font(true, 38.0f, 400);
    f->ico_40 = get_cached_font(true, 40.0f, 400);

    if (!f->label || !f->display_b || !f->ico_16 || !f->ico_40) {
        ui_theme_destroy();
        return -3;
    }

    lv_style_transition_dsc_init(&g_press_in_trans, g_press_trans_props,
                                 lv_anim_path_linear, 0, 0, NULL);
    lv_style_transition_dsc_init(&g_press_out_trans, g_press_trans_props,
                                 lv_anim_path_ease_out, 130, 0, NULL);
    return 0;
}

void ui_theme_destroy(void) {
    for (int i = 0; i < g_theme.cache_count; i++) {
        if (g_theme.cache[i].font) {
            lv_freetype_font_delete(g_theme.cache[i].font);
            g_theme.cache[i].font = NULL;
        }
    }
    free(g_theme.cache);
    g_theme.cache = NULL;
    g_theme.cache_count = 0;
    g_theme.cache_cap = 0;
    memset(&g_theme.fonts, 0, sizeof(g_theme.fonts));

    if (g_theme.inter_fd >= 0) {
        close(g_theme.inter_fd);
        g_theme.inter_fd = -1;
    }
    if (g_theme.icons_fd >= 0) {
        close(g_theme.icons_fd);
        g_theme.icons_fd = -1;
    }
    g_theme.initialized = false;
}

float ui_scale(void) {
    return g_theme.scale > 0.0f ? g_theme.scale : 1.0f;
}

const ui_fonts_t *ui_fonts(void) {
    return &g_theme.fonts;
}

lv_font_t *ui_font_inter(float logical_px, int weight) {
    return get_cached_font(false, logical_px, (int32_t)weight);
}

lv_font_t *ui_font_icon(float logical_px) {
    return get_cached_font(true, logical_px, 400);
}

void ui_set_scrollable(lv_obj_t *obj, bool scrollable) {
    if (!obj) {
        return;
    }
    lv_obj_set_scrollable(obj, scrollable);
}

void ui_set_press_feedback(lv_obj_t *obj) {
    if (!obj) {
        return;
    }
    lv_obj_set_style_bg_color(obj, ui_color(UI_COL_BRIGHT), LV_STATE_PRESSED);
    lv_obj_set_style_bg_opa(obj, UI_OPA_PRESSED, LV_STATE_PRESSED);
    lv_obj_set_style_border_color(obj, ui_color(UI_COL_BRIGHT), LV_STATE_PRESSED);
    lv_obj_set_style_border_opa(obj, UI_OPA_PRESSED_BDR, LV_STATE_PRESSED);
    lv_obj_set_style_transition(obj, &g_press_in_trans, LV_STATE_PRESSED);
    lv_obj_set_style_transition(obj, &g_press_out_trans, 0);
}

void ui_set_press_opa_feedback(lv_obj_t *obj) {
    if (!obj) {
        return;
    }
    lv_obj_set_style_opa(obj, 180, LV_STATE_PRESSED);
    lv_obj_set_style_transition(obj, &g_press_in_trans, LV_STATE_PRESSED);
    lv_obj_set_style_transition(obj, &g_press_out_trans, 0);
}

static uint32_t mix_chan(uint32_t a, uint32_t b, float factor) {
    long v = lroundf((float)a + (float)((int32_t)b - (int32_t)a) * factor);
    if (v < 0) return 0;
    if (v > 255) return 255;
    return (uint32_t)v;
}

ui_rgb_t ui_mix_rgb(ui_rgb_t a, ui_rgb_t b, float factor) {
    if (factor <= 0.0f) {
        return a & 0x00ffffffu;
    }
    if (factor >= 1.0f) {
        return b & 0x00ffffffu;
    }
    return (mix_chan((a >> 16) & 0xffu, (b >> 16) & 0xffu, factor) << 16) |
           (mix_chan((a >> 8) & 0xffu, (b >> 8) & 0xffu, factor) << 8) |
           mix_chan(a & 0xffu, b & 0xffu, factor);
}

ui_rgb_t ui_error_text_color(void) {
    return ui_mix_rgb(UI_COL_BAD, UI_COL_BRIGHT, 0.25f);
}

static void spinner_rot_exec_cb(void *obj, int32_t v) {
    lv_arc_set_rotation((lv_obj_t *)obj, v);
}

lv_obj_t *ui_spinner_create(lv_obj_t *parent, int32_t size, int32_t stroke_px) {
    if (stroke_px < 1) {
        stroke_px = 1;
    }
    lv_obj_t *arc = lv_arc_create(parent);
    lv_obj_remove_style_all(arc);
    lv_obj_set_size(arc, size, size);
    lv_obj_set_clickable(arc, false);
    ui_set_scrollable(arc, false);
    lv_arc_set_bg_angles(arc, 0, 360);
    lv_arc_set_angles(arc, 0, 105);
    lv_arc_set_rotation(arc, 270);
    lv_obj_set_style_arc_width(arc, stroke_px, LV_PART_MAIN);
    lv_obj_set_style_arc_width(arc, stroke_px, LV_PART_INDICATOR);
    lv_obj_set_style_arc_rounded(arc, true, LV_PART_MAIN);
    lv_obj_set_style_arc_rounded(arc, true, LV_PART_INDICATOR);
    lv_obj_set_style_arc_color(arc, ui_color(UI_COL_BRIGHT), LV_PART_MAIN);
    lv_obj_set_style_arc_opa(arc, UI_OPA_TRACK, LV_PART_MAIN);
    lv_obj_set_style_arc_opa(arc, LV_OPA_COVER, LV_PART_INDICATOR);
    lv_obj_set_hidden(arc, true);
    return arc;
}

void ui_spinner_set_active(lv_obj_t *arc, bool active, ui_rgb_t color) {
    if (!arc) {
        return;
    }
    if (active) {
        lv_obj_set_style_arc_color(arc, ui_color(color), LV_PART_INDICATOR);
        lv_obj_set_hidden(arc, false);
        if (!lv_anim_get(arc, spinner_rot_exec_cb)) {
            lv_anim_t a;
            lv_anim_init(&a);
            lv_anim_set_var(&a, arc);
            lv_anim_set_exec_cb(&a, spinner_rot_exec_cb);
            lv_anim_set_values(&a, 0, 360);
            lv_anim_set_duration(&a, 900);
            lv_anim_set_repeat_count(&a, LV_ANIM_REPEAT_INFINITE);
            lv_anim_set_path_cb(&a, lv_anim_path_linear);
            lv_anim_start(&a);
        }
    } else {
        lv_anim_delete(arc, spinner_rot_exec_cb);
        lv_obj_set_hidden(arc, true);
    }
}

void ui_start_ease_anim(void *var, lv_anim_exec_xcb_t cb,
                        int32_t from, int32_t to, uint32_t ms) {
    lv_anim_t a;
    lv_anim_init(&a);
    lv_anim_set_var(&a, var);
    lv_anim_set_exec_cb(&a, cb);
    lv_anim_set_values(&a, from, to);
    lv_anim_set_duration(&a, ms);
    lv_anim_set_path_cb(&a, lv_anim_path_ease_out);
    lv_anim_start(&a);
}

void ui_action_apply_card_border(lv_obj_t *card, ui_action_state_t action,
                                 ui_rgb_t rest_bg, lv_opa_t rest_bg_opa,
                                 ui_rgb_t rest_bdr, lv_opa_t rest_bdr_opa) {
    if (!card) {
        return;
    }
    switch (action) {
    case UI_ACTION_ERROR:
        lv_obj_set_style_bg_color(card, ui_color(UI_COL_BAD), 0);
        lv_obj_set_style_bg_opa(card, UI_OPA_ERR_BG, 0);
        lv_obj_set_style_border_color(card, ui_color(UI_COL_BAD), 0);
        lv_obj_set_style_border_opa(card, UI_OPA_ERR_BDR, 0);
        break;
    case UI_ACTION_BUSY:
        lv_obj_set_style_bg_color(card, ui_color(rest_bg), 0);
        lv_obj_set_style_bg_opa(card, rest_bg_opa, 0);
        lv_obj_set_style_border_color(card, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_border_opa(card, UI_OPA_BUSY_BDR, 0);
        break;
    case UI_ACTION_NONE:
    default:
        lv_obj_set_style_bg_color(card, ui_color(rest_bg), 0);
        lv_obj_set_style_bg_opa(card, rest_bg_opa, 0);
        lv_obj_set_style_border_color(card, ui_color(rest_bdr), 0);
        lv_obj_set_style_border_opa(card, rest_bdr_opa, 0);
        break;
    }
}

lv_obj_t *ui_make_card(lv_obj_t *parent, int32_t w, int32_t h) {
    float sc = ui_scale();
    lv_obj_t *card = lv_obj_create(parent);
    lv_obj_remove_style_all(card);
    if (w >= 0) {
        lv_obj_set_width(card, w);
    }
    if (h >= 0) {
        lv_obj_set_height(card, h);
    }
    lv_obj_set_style_bg_color(card, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(card, UI_OPA_CARD, 0);
    lv_obj_set_style_border_color(card, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_border_opa(card, UI_OPA_BORDER, 0);
    lv_obj_set_style_border_width(card, ui_hairline_w(sc), 0);
    lv_obj_set_style_radius(card, ui_S(sc, UI_RADIUS_LOGICAL), 0);
    ui_set_scrollable(card, false);
    return card;
}

lv_obj_t *ui_make_label(lv_obj_t *parent, const char *text, const lv_font_t *font, ui_rgb_t rgb) {
    lv_obj_t *lbl = lv_label_create(parent);
    lv_label_set_text(lbl, ui_str(text));
    if (font) {
        lv_obj_set_style_text_font(lbl, font, 0);
    }
    lv_obj_set_style_text_color(lbl, ui_color(rgb), 0);
    return lbl;
}

void ui_set_label_text(lv_obj_t *label, const char *text) {
    if (!label) {
        return;
    }
    const char *want = ui_str(text);
    const char *cur = lv_label_get_text(label);
    if (cur && strcmp(cur, want) == 0) {
        return;
    }
    lv_label_set_text(label, want);
}
