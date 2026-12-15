#include "ui_internal.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct {
    lv_obj_t *card;
    lv_obj_t *bubble;
    lv_obj_t *glyph_lbl;
    lv_obj_t *label_lbl;
    lv_obj_t *value_lbl;
} stat_tile_slot_t;

typedef struct {
    lv_obj_t *root;
    int32_t grid_w;
    lv_obj_t *grid;
    stat_tile_slot_t *slots;
    int count;

    int volume;
    int dragged_vol;
    bool night_muted;
    bool vol_dragging;
    bool press_in_icon;
    int32_t press_x;

    lv_obj_t *sound_section;
    lv_obj_t *night_lbl;
    lv_obj_t *slider_box;
    lv_obj_t *mute_well;
    lv_obj_t *vol_icon;
    lv_obj_t *vol_lbl;
    lv_obj_t *pct_lbl;
} stats_ctx_t;

static void stats_delete_cb(lv_event_t *e) {
    stats_ctx_t *ctx = (stats_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    free(ctx->slots);
    free(ctx);
}

static ui_rgb_t tone_color(ui_stat_tone_t tone) {
    switch (tone) {
    case UI_STAT_GOOD: return UI_COL_GOOD;
    case UI_STAT_WARN: return UI_COL_WARN;
    case UI_STAT_BAD:  return UI_COL_BAD;
    case UI_STAT_PLAIN:
    default:           return UI_COL_MUTED;
    }
}

static void rebuild_tiles(stats_ctx_t *ctx, int count) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_clean(ctx->grid);
    free(ctx->slots);
    ctx->slots = NULL;
    ctx->count = count;

    if (count <= 0) {
        lv_obj_set_height(ctx->grid, 0);
        return;
    }

    int32_t gap = ui_S(sc, UI_GAP_LOGICAL);
    int32_t tile_h = ui_S(sc, 88.0f);
    int32_t col_w = (ctx->grid_w - gap) / 2;
    int32_t rows = (count + 1) / 2;
    int32_t grid_h = rows * (tile_h + gap) - gap;
    lv_obj_set_size(ctx->grid, ctx->grid_w, grid_h);

    ctx->slots = (stat_tile_slot_t *)calloc((size_t)count, sizeof(stat_tile_slot_t));
    if (!ctx->slots) {
        ctx->count = 0;
        return;
    }

    int32_t bsz = ui_S(sc, 30.0f);
    int32_t pad = ui_S(sc, 14.0f);

    for (int i = 0; i < count; i++) {
        stat_tile_slot_t *s = &ctx->slots[i];

        s->card = ui_make_card(ctx->grid, col_w, tile_h);
        lv_obj_set_clickable(s->card, false);
        lv_obj_set_pos(s->card, (i % 2) * (col_w + gap), (i / 2) * (tile_h + gap));

        s->bubble = lv_obj_create(s->card);
        lv_obj_remove_style_all(s->bubble);
        lv_obj_set_clickable(s->bubble, false);
        ui_set_scrollable(s->bubble, false);
        lv_obj_set_size(s->bubble, bsz, bsz);
        lv_obj_set_pos(s->bubble, col_w - bsz - ui_S(sc, 12.0f), ui_S(sc, 12.0f));
        lv_obj_set_style_radius(s->bubble, bsz / 2, 0);

        s->glyph_lbl = ui_make_label(s->bubble, "", f->ico_17, UI_COL_MUTED);
        lv_obj_center(s->glyph_lbl);

        int32_t lw = col_w - pad - ui_S(sc, 50.0f);
        if (lw < 10) lw = 10;
        s->label_lbl = ui_make_label(s->card, "", ui_font_inter(13.5f, 500), UI_COL_MUTED);
        lv_obj_set_pos(s->label_lbl, pad, ui_S(sc, 18.0f));
        lv_obj_set_width(s->label_lbl, lw);
        lv_label_set_long_mode(s->label_lbl, LV_LABEL_LONG_MODE_DOTS);

        int32_t vw = col_w - 2 * pad;
        if (vw < 10) vw = 10;
        s->value_lbl = ui_make_label(s->card, "", f->value_sb, UI_COL_TEXT);
        lv_obj_set_width(s->value_lbl, vw);
        lv_label_set_long_mode(s->value_lbl, LV_LABEL_LONG_MODE_DOTS);
        lv_obj_align(s->value_lbl, LV_ALIGN_BOTTOM_LEFT, pad, -pad);
    }
}

lv_obj_t *ui_stats_page_create(lv_obj_t *parent, int32_t width) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t margin = ui_S(sc, UI_MARGIN_LOGICAL);
    int32_t gap = ui_S(sc, UI_GAP_LOGICAL);
    int32_t grid_w = width - 2 * margin;
    if (grid_w < 20) grid_w = 20;

    lv_obj_t *obj = lv_obj_create(parent);
    lv_obj_remove_style_all(obj);
    lv_obj_set_size(obj, width, LV_SIZE_CONTENT);
    ui_set_scrollable(obj, false);
    lv_obj_set_style_pad_left(obj, margin, 0);
    lv_obj_set_style_pad_right(obj, margin, 0);
    lv_obj_set_style_pad_top(obj, ui_S(sc, 4.0f), 0);
    lv_obj_set_style_pad_bottom(obj, margin, 0);
    lv_obj_set_style_pad_row(obj, gap, 0);
    lv_obj_set_layout(obj, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(obj, LV_FLEX_FLOW_COLUMN);

    lv_obj_t *hdr = lv_obj_create(obj);
    lv_obj_remove_style_all(hdr);
    lv_obj_set_size(hdr, grid_w, ui_S(sc, 34.0f));
    ui_set_scrollable(hdr, false);
    lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    ui_make_label(hdr, "Panel stats", f->heading_b, UI_COL_TEXT);

    stats_ctx_t *ctx = (stats_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->root = obj;
    ctx->grid_w = grid_w;
    ctx->grid = lv_obj_create(obj);
    lv_obj_remove_style_all(ctx->grid);
    lv_obj_set_size(ctx->grid, grid_w, 0);
    ui_set_scrollable(ctx->grid, false);

    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, stats_delete_cb, LV_EVENT_DELETE, ctx);
    return obj;
}

void ui_stats_page_update(lv_obj_t *obj, const ui_stat_tile_t *tiles, int count) {
    if (!obj) {
        return;
    }
    stats_ctx_t *ctx = (stats_ctx_t *)lv_obj_get_user_data(obj);
    if (!ctx) {
        return;
    }
    int n = (tiles && count > 0) ? count : 0;
    if (n != ctx->count) {
        rebuild_tiles(ctx, n);
    }
    for (int i = 0; i < ctx->count; i++) {
        const ui_stat_tile_t *t = &tiles[i];
        stat_tile_slot_t *s = &ctx->slots[i];
        bool lit = (t->tone != UI_STAT_PLAIN);
        ui_rgb_t accent = tone_color(t->tone);

        lv_obj_set_style_bg_color(s->bubble, ui_color(lit ? accent : UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(s->bubble, lit ? 56 : UI_OPA_WELL, 0);
        ui_set_label_text(s->glyph_lbl, t->glyph);
        lv_obj_set_style_text_color(s->glyph_lbl, ui_color(lit ? accent : UI_COL_MUTED), 0);
        ui_set_label_text(s->label_lbl, t->label);
        ui_set_label_text(s->value_lbl, t->value);
    }
}

static int slider_pointer_vol(lv_obj_t *obj, lv_point_t pt) {
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    float w = (float)(a.x2 - a.x1 + 1);
    if (w <= 1.0f) {
        return 0;
    }
    float raw = (float)(pt.x - a.x1) / w;
    if (raw < 0.0f) raw = 0.0f;
    if (raw > 1.0f) raw = 1.0f;
    return ui_clamp_volume((int)lroundf(raw * 100.0f));
}

static void refresh_audio_visual(stats_ctx_t *ctx) {
    if (!ctx || !ctx->sound_section) {
        return;
    }
    int shown = ctx->vol_dragging ? ctx->dragged_vol : ctx->volume;

    ui_set_label_text(ctx->night_lbl, ctx->night_muted ? "Muted at night" : "");
    ui_set_label_text(ctx->vol_icon, ui_volume_glyph(shown, ctx->night_muted));
    lv_obj_set_style_text_color(ctx->vol_icon,
                                ui_color(ui_volume_icon_color(shown, ctx->night_muted)), 0);

    ui_rgb_t txt_col = shown > 0 ? UI_COL_BRIGHT : UI_COL_MUTED;
    lv_obj_set_style_text_color(ctx->vol_lbl, ui_color(txt_col), 0);
    lv_obj_set_style_text_color(ctx->pct_lbl, ui_color(txt_col), 0);

    if (shown == 0) {
        ui_set_label_text(ctx->pct_lbl, "Muted");
    } else {
        char buf[16];
        snprintf(buf, sizeof(buf), "%d%%", shown);
        ui_set_label_text(ctx->pct_lbl, buf);
    }
    lv_obj_invalidate(ctx->slider_box);
}

static void slider_draw_cb(lv_event_t *e) {
    stats_ctx_t *ctx = (stats_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    int shown = ctx->vol_dragging ? ctx->dragged_vol : ctx->volume;
    if (shown <= 0) {
        return;
    }

    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_layer_t *layer = lv_event_get_layer(e);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    float x1 = (float)a.x1, y1 = (float)a.y1;
    float w = (float)(a.x2 - a.x1 + 1), h = (float)(a.y2 - a.y1 + 1);
    float fill_w = w * ((float)shown / 100.0f);
    if (fill_w <= 0.5f) {
        return;
    }
    float r = fminf(UI_RADIUS_LOGICAL * ui_scale(), fill_w * 0.5f);

    ui_rgb_t col = ctx->night_muted ? UI_COL_MUTED : UI_COL_PRIMARY;
    lv_opa_t opa_start = ctx->night_muted ? 40 : 115;
    lv_opa_t opa_end = ctx->night_muted ? 84 : 205;

    lv_draw_vector_dsc_t *dsc = lv_draw_vector_dsc_create(layer);
    lv_vector_path_t *p = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_append_rectangle(p, x1, y1, fill_w, h, r, r);

    lv_grad_stop_t stops[2] = {
        { .color = ui_color(col), .opa = opa_start, .frac = 0 },
        { .color = ui_color(col), .opa = opa_end, .frac = 255 },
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
    stats_ctx_t *ctx = (stats_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_event_code_t code = lv_event_get_code(e);
    float sc = ui_scale();

    lv_indev_t *indev = lv_indev_active();
    lv_point_t pt = { 0, 0 };
    if (indev) {
        lv_indev_get_point(indev, &pt);
    }

    if (code == LV_EVENT_PRESSED) {
        lv_area_t a;
        lv_obj_get_coords(obj, &a);
        ctx->press_x = pt.x;
        ctx->press_in_icon = (pt.x - a.x1) < ui_S(sc, 56.0f);
        ctx->vol_dragging = false;
        if (ctx->press_in_icon) {
            lv_obj_set_style_bg_opa(ctx->mute_well, UI_OPA_PRESSED, 0);
        } else {
            ctx->vol_dragging = true;
            ctx->dragged_vol = slider_pointer_vol(obj, pt);
            refresh_audio_visual(ctx);
        }
    } else if (code == LV_EVENT_PRESSING) {
        bool started = false;
        if (!ctx->vol_dragging) {
            int32_t dx = pt.x - ctx->press_x;
            if (dx < 0) dx = -dx;
            if (dx >= ui_S(sc, 8.0f)) {
                lv_obj_set_style_bg_opa(ctx->mute_well, UI_OPA_LINE, 0);
                ctx->vol_dragging = true;
                started = true;
            }
        }
        if (ctx->vol_dragging) {
            int vol = slider_pointer_vol(obj, pt);
            if (started || vol != ctx->dragged_vol) {
                ctx->dragged_vol = vol;
                refresh_audio_visual(ctx);
            }
        }
    } else if (code == LV_EVENT_RELEASED) {
        lv_obj_set_style_bg_opa(ctx->mute_well, UI_OPA_LINE, 0);
        bool tap_mute = ctx->press_in_icon && !ctx->vol_dragging;
        ctx->press_in_icon = false;
        if (tap_mute) {
            ui_push_volume_toggle_mute();
        } else {
            if (indev) {
                ctx->dragged_vol = slider_pointer_vol(obj, pt);
            }
            ctx->vol_dragging = false;
            ctx->volume = ctx->dragged_vol;
            refresh_audio_visual(ctx);
            ui_push_volume_set(ctx->volume);
        }
    } else if (code == LV_EVENT_PRESS_LOST) {
        lv_obj_set_style_bg_opa(ctx->mute_well, UI_OPA_LINE, 0);
        ctx->press_in_icon = false;
        if (ctx->vol_dragging) {
            ctx->vol_dragging = false;
            refresh_audio_visual(ctx);
        }
    }
}

static void build_sound_section(stats_ctx_t *ctx) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t gap = ui_S(sc, UI_GAP_LOGICAL);

    lv_obj_t *sec = lv_obj_create(ctx->root);
    lv_obj_remove_style_all(sec);
    lv_obj_set_size(sec, ctx->grid_w, LV_SIZE_CONTENT);
    ui_set_scrollable(sec, false);
    lv_obj_set_style_pad_top(sec, ui_S(sc, 12.0f), 0);
    lv_obj_set_style_pad_row(sec, gap, 0);
    lv_obj_set_layout(sec, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(sec, LV_FLEX_FLOW_COLUMN);

    lv_obj_t *hdr = lv_obj_create(sec);
    lv_obj_remove_style_all(hdr);
    lv_obj_set_size(hdr, ctx->grid_w, ui_S(sc, 26.0f));
    ui_set_scrollable(hdr, false);
    lv_obj_set_style_pad_hor(hdr, ui_S(sc, 4.0f), 0);
    lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_SPACE_BETWEEN, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);

    lv_obj_t *title_lbl = ui_make_label(hdr, "SOUND", f->caption_sb, UI_COL_MUTED);
    lv_obj_set_style_text_letter_space(title_lbl, ui_S(sc, 0.8f), 0);
    ctx->night_lbl = ui_make_label(hdr, "", f->caption_sb, UI_COL_WARN);

    lv_obj_t *box = ui_make_card(sec, ctx->grid_w, ui_S(sc, 64.0f));
    lv_obj_set_clickable(box, true);
    /* Prevent horizontal or vertical drags on the volume pill from chaining into pager/page scroll. */
    lv_obj_set_scroll_chain_hor(box, false);
    lv_obj_set_scroll_chain_ver(box, false);
    lv_obj_set_style_pad_hor(box, ui_S(sc, 14.0f), 0);
    lv_obj_set_style_pad_column(box, ui_S(sc, 10.0f), 0);
    lv_obj_set_layout(box, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(box, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(box, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);

    lv_obj_add_event_cb(box, slider_draw_cb, LV_EVENT_DRAW_MAIN, ctx);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_PRESSED, ctx);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_PRESSING, ctx);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_RELEASED, ctx);
    lv_obj_add_event_cb(box, slider_input_cb, LV_EVENT_PRESS_LOST, ctx);

    int32_t well_sz = ui_S(sc, 38.0f);
    lv_obj_t *well = lv_obj_create(box);
    lv_obj_remove_style_all(well);
    lv_obj_set_size(well, well_sz, well_sz);
    lv_obj_set_style_radius(well, well_sz / 2, 0);
    lv_obj_set_style_bg_color(well, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(well, UI_OPA_LINE, 0);
    lv_obj_set_clickable(well, false);
    ui_set_scrollable(well, false);

    ctx->vol_icon = ui_make_label(well, UI_MDI_VOL_OFF, f->ico_20, UI_COL_MUTED);
    lv_obj_center(ctx->vol_icon);
    lv_obj_set_clickable(ctx->vol_icon, false);

    ctx->vol_lbl = ui_make_label(box, "Volume", f->body_sb, UI_COL_BRIGHT);
    lv_obj_set_flex_grow(ctx->vol_lbl, 1);
    lv_obj_set_clickable(ctx->vol_lbl, false);

    ctx->pct_lbl = ui_make_label(box, "0%", f->body_sb, UI_COL_BRIGHT);
    lv_obj_set_clickable(ctx->pct_lbl, false);

    ctx->sound_section = sec;
    ctx->slider_box = box;
    ctx->mute_well = well;
}

void ui_stats_page_set_audio(lv_obj_t *obj, bool enabled, int volume, bool night_muted) {
    if (!obj) {
        return;
    }
    stats_ctx_t *ctx = (stats_ctx_t *)lv_obj_get_user_data(obj);
    if (!ctx) {
        return;
    }
    int vol = ui_clamp_volume(volume);
    bool night_changed = (ctx->night_muted != night_muted);
    ctx->volume = vol;
    ctx->night_muted = night_muted;

    if (!enabled) {
        if (ctx->sound_section) {
            lv_obj_delete(ctx->sound_section);
            ctx->sound_section = NULL;
            ctx->night_lbl = NULL;
            ctx->slider_box = NULL;
            ctx->mute_well = NULL;
            ctx->vol_icon = NULL;
            ctx->vol_lbl = NULL;
            ctx->pct_lbl = NULL;
        }
        ctx->vol_dragging = false;
        ctx->press_in_icon = false;
        return;
    }

    if (!ctx->sound_section) {
        build_sound_section(ctx);
        refresh_audio_visual(ctx);
        return;
    }

    if (!ctx->vol_dragging || night_changed) {
        refresh_audio_visual(ctx);
    }
}
