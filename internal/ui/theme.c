#define _GNU_SOURCE

#include "ui_internal.h"

#include <errno.h>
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
    int32_t bw = (int32_t)fmaxf(1.0f, sc * 0.6f);
    lv_obj_set_style_border_width(card, bw, 0);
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
