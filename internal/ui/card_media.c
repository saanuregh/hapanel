#include "ui_internal.h"

#include <math.h>
#include <stdlib.h>
#include <string.h>

#define MDI_SPEAKER    "\xF3\xB0\x93\x83" /* U+F04C3 */
#define MDI_MUSIC      "\xF3\xB0\x93\x87" /* U+F04C7 */
#define MDI_PREV       "\xF3\xB0\x92\xAE" /* U+F04AE */
#define MDI_PAUSE      "\xF3\xB0\x8F\xA4" /* U+F03E4 */
#define MDI_PLAY       "\xF3\xB0\x90\x8A" /* U+F040A */
#define MDI_NEXT       "\xF3\xB0\x92\xAD" /* U+F04AD */

typedef struct {
    int page;
    int section;
    int card;
    int32_t width;
    int32_t text_w;

    lv_obj_t *art_img;
    lv_obj_t *fallback_box;
    lv_obj_t *content;
    lv_obj_t *title_lbl;
    lv_obj_t *artist_lbl;
    lv_obj_t *prev_btn;
    lv_obj_t *play_btn;
    lv_obj_t *next_btn;
    lv_obj_t *prev_ico;
    lv_obj_t *play_ico;
    lv_obj_t *next_ico;
    lv_obj_t *prev_spin;
    lv_obj_t *play_spin;
    lv_obj_t *next_spin;
    lv_obj_t *prog_track;
    lv_obj_t *prog_fill;

    lv_draw_buf_t *art_buf;
    uint64_t art_gen;
    int32_t art_w;
    int32_t art_h;
} media_ctx_t;

static void media_delete_cb(lv_event_t *e) {
    media_ctx_t *ctx = (media_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    if (ctx->art_img) {
        lv_image_set_src(ctx->art_img, NULL);
    }
    if (ctx->art_buf) {
        lv_draw_buf_destroy(ctx->art_buf);
        ctx->art_buf = NULL;
    }
    free(ctx);
}

static void media_prev_cb(lv_event_t *e) {
    media_ctx_t *ctx = (media_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        ui_push_card_action(ctx->page, ctx->section, ctx->card, "media", "media_previous_track");
    }
}

static void media_play_cb(lv_event_t *e) {
    media_ctx_t *ctx = (media_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        ui_push_card_action(ctx->page, ctx->section, ctx->card, "media", "media_play_pause");
    }
}

static void media_next_cb(lv_event_t *e) {
    media_ctx_t *ctx = (media_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        ui_push_card_action(ctx->page, ctx->section, ctx->card, "media", "media_next_track");
    }
}

static lv_obj_t *make_ctrl_btn(lv_obj_t *parent, const char *glyph, const lv_font_t *font,
                               lv_event_cb_t cb, media_ctx_t *ctx,
                               lv_obj_t **out_lbl, lv_obj_t **out_spin) {
    float sc = ui_scale();
    int32_t bw = ui_S(sc, 48.0f);
    int32_t bh = ui_S(sc, 44.0f);
    int32_t stroke = ui_S(sc, 2.5f);
    if (stroke < 2) {
        stroke = 2;
    }

    lv_obj_t *btn = lv_obj_create(parent);
    lv_obj_remove_style_all(btn);
    lv_obj_set_size(btn, bw, bh);
    lv_obj_set_style_radius(btn, bh / 2, 0);
    lv_obj_set_style_bg_color(btn, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(btn, LV_OPA_TRANSP, 0);
    ui_set_press_feedback(btn);
    lv_obj_set_clickable(btn, true);
    ui_set_scrollable(btn, false);
    lv_obj_add_event_cb(btn, cb, LV_EVENT_CLICKED, ctx);

    lv_obj_t *ico = ui_make_label(btn, glyph, font, UI_COL_TEXT);
    lv_obj_center(ico);
    lv_obj_t *spin = ui_spinner_create(btn, ui_S(sc, 22.0f), stroke);
    lv_obj_center(spin);
    if (out_lbl) {
        *out_lbl = ico;
    }
    if (out_spin) {
        *out_spin = spin;
    }
    return btn;
}

static void apply_media_btn(lv_obj_t *btn, lv_obj_t *ico, lv_obj_t *spin,
                            const char *rest_glyph, ui_action_state_t action) {
    if (!btn || !ico || !spin) {
        return;
    }
    int32_t bw = ui_hairline_w(ui_scale());
    switch (action) {
    case UI_ACTION_BUSY:
        lv_obj_set_hidden(ico, true);
        ui_spinner_set_active(spin, true, UI_COL_TEXT);
        lv_obj_set_style_bg_color(btn, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(btn, LV_OPA_TRANSP, 0);
        lv_obj_set_style_border_width(btn, 0, 0);
        break;
    case UI_ACTION_ERROR:
        ui_spinner_set_active(spin, false, UI_COL_TEXT);
        lv_obj_set_hidden(ico, false);
        ui_set_label_text(ico, UI_MDI_ERROR);
        lv_obj_set_style_text_color(ico, ui_color(UI_COL_BAD), 0);
        lv_obj_set_style_bg_color(btn, ui_color(UI_COL_BAD), 0);
        lv_obj_set_style_bg_opa(btn, 0x30, 0);
        lv_obj_set_style_border_width(btn, bw, 0);
        lv_obj_set_style_border_color(btn, ui_color(UI_COL_BAD), 0);
        lv_obj_set_style_border_opa(btn, UI_OPA_ERR_BDR, 0);
        break;
    case UI_ACTION_NONE:
    default:
        ui_spinner_set_active(spin, false, UI_COL_TEXT);
        lv_obj_set_hidden(ico, false);
        ui_set_label_text(ico, rest_glyph);
        lv_obj_set_style_text_color(ico, ui_color(UI_COL_TEXT), 0);
        lv_obj_set_style_bg_color(btn, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(btn, LV_OPA_TRANSP, 0);
        lv_obj_set_style_border_width(btn, 0, 0);
        break;
    }
}

static void media_sync_art(media_ctx_t *ctx, const ui_media_t *m) {
    bool valid_art = m->active && m->has_art && m->art_bgra &&
                     m->art_width > 0 && m->art_height > 0 &&
                     m->art_len >= m->art_width * m->art_height * 4;
    if (!valid_art) {
        if (ctx->art_img) {
            lv_obj_set_hidden(ctx->art_img, true);
        }
        if (ctx->fallback_box) {
            lv_obj_set_hidden(ctx->fallback_box, !m->active);
        }
        return;
    }

    if (!ctx->art_buf || ctx->art_gen != m->art_gen ||
        ctx->art_w != m->art_width || ctx->art_h != m->art_height) {
        lv_draw_buf_t *nbuf = lv_draw_buf_create((uint32_t)m->art_width,
                                                 (uint32_t)m->art_height,
                                                 LV_COLOR_FORMAT_ARGB8888, 0);
        if (nbuf) {
            size_t row_bytes = (size_t)m->art_width * 4u;
            uint32_t stride = nbuf->header.stride;
            for (int32_t y = 0; y < m->art_height; y++) {
                memcpy(nbuf->data + (size_t)y * stride,
                       m->art_bgra + (size_t)y * row_bytes,
                       row_bytes);
            }
            lv_image_set_src(ctx->art_img, nbuf);
            if (ctx->art_buf) {
                lv_draw_buf_destroy(ctx->art_buf);
            }
            ctx->art_buf = nbuf;
            ctx->art_gen = m->art_gen;
            ctx->art_w = m->art_width;
            ctx->art_h = m->art_height;
        }
    }

    lv_obj_set_hidden(ctx->art_img, ctx->art_buf == NULL);
    lv_obj_set_hidden(ctx->fallback_box, ctx->art_buf != NULL);
}

lv_obj_t *ui_card_media_create(lv_obj_t *parent, int page, int section, int card,
                               int32_t width, const ui_media_t *m) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t card_h = ui_S(sc, 124.0f);
    int32_t pad_l = ui_S(sc, 16.0f);
    int32_t text_right = card_h + ui_S(sc, 8.0f);
    int32_t text_w = width - pad_l - text_right;
    if (text_w < ui_S(sc, 40.0f)) {
        text_w = ui_S(sc, 40.0f);
    }

    lv_obj_t *obj = ui_make_card(parent, width, (m && m->active) ? card_h : 0);
    media_ctx_t *ctx = (media_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->page = page;
    ctx->section = section;
    ctx->card = card;
    ctx->width = width;
    ctx->text_w = text_w;
    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, media_delete_cb, LV_EVENT_DELETE, ctx);

    /* Right-side square album art */
    ctx->art_img = lv_image_create(obj);
    lv_obj_remove_style_all(ctx->art_img);
    lv_obj_set_pos(ctx->art_img, width - card_h, 0);
    lv_obj_set_size(ctx->art_img, card_h, card_h);
    lv_image_set_inner_align(ctx->art_img, LV_IMAGE_ALIGN_STRETCH);
    lv_obj_set_hidden(ctx->art_img, true);

    /* Right-side speaker fallback when no art */
    int32_t fb_pad = ui_S(sc, 8.0f);
    int32_t fb_sz = card_h - 2 * fb_pad;
    ctx->fallback_box = lv_obj_create(obj);
    lv_obj_remove_style_all(ctx->fallback_box);
    lv_obj_set_pos(ctx->fallback_box, width - fb_sz - fb_pad, fb_pad);
    lv_obj_set_size(ctx->fallback_box, fb_sz, fb_sz);
    lv_obj_set_style_radius(ctx->fallback_box, ui_S(sc, 12.0f), 0);
    lv_obj_set_style_bg_color(ctx->fallback_box, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(ctx->fallback_box, UI_OPA_WELL, 0);
    ui_set_scrollable(ctx->fallback_box, false);

    lv_obj_t *spk = ui_make_label(ctx->fallback_box, MDI_SPEAKER, ui_font_icon(44.0f), UI_COL_MUTED);
    lv_obj_center(spk);

    /* Left-side text + controls + progress container */
    ctx->content = lv_obj_create(obj);
    lv_obj_remove_style_all(ctx->content);
    lv_obj_set_pos(ctx->content, 0, 0);
    lv_obj_set_size(ctx->content, width, card_h);
    ui_set_scrollable(ctx->content, false);

    lv_obj_t *text_col = lv_obj_create(ctx->content);
    lv_obj_remove_style_all(text_col);
    lv_obj_set_pos(text_col, pad_l, ui_S(sc, 12.0f));
    lv_obj_set_size(text_col, text_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(text_col, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(text_col, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(text_col, ui_S(sc, 2.0f), 0);
    ui_set_scrollable(text_col, false);

    lv_obj_t *title_row = lv_obj_create(text_col);
    lv_obj_remove_style_all(title_row);
    lv_obj_set_size(title_row, text_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(title_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(title_row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(title_row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(title_row, ui_S(sc, 6.0f), 0);
    ui_set_scrollable(title_row, false);

    ui_make_label(title_row, MDI_MUSIC, f->ico_17, UI_COL_GOOD);
    ctx->title_lbl = ui_make_label(title_row, "", f->value_sb, UI_COL_TEXT);
    lv_obj_set_flex_grow(ctx->title_lbl, 1);
    lv_label_set_long_mode(ctx->title_lbl, LV_LABEL_LONG_MODE_DOTS);

    ctx->artist_lbl = ui_make_label(text_col, "", f->label, UI_COL_MUTED);
    lv_obj_set_width(ctx->artist_lbl, text_w);
    lv_label_set_long_mode(ctx->artist_lbl, LV_LABEL_LONG_MODE_DOTS);

    lv_obj_t *ctrl_row = lv_obj_create(ctx->content);
    lv_obj_remove_style_all(ctrl_row);
    lv_obj_set_pos(ctrl_row, ui_S(sc, 6.0f), card_h - ui_S(sc, 16.0f) - ui_S(sc, 44.0f));
    lv_obj_set_size(ctrl_row, LV_SIZE_CONTENT, ui_S(sc, 44.0f));
    lv_obj_set_layout(ctrl_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctrl_row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(ctrl_row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    ui_set_scrollable(ctrl_row, false);

    ctx->prev_btn = make_ctrl_btn(ctrl_row, MDI_PREV, f->ico_28, media_prev_cb, ctx,
                                  &ctx->prev_ico, &ctx->prev_spin);
    ctx->play_btn = make_ctrl_btn(ctrl_row, MDI_PLAY, ui_font_icon(34.0f), media_play_cb, ctx,
                                  &ctx->play_ico, &ctx->play_spin);
    ctx->next_btn = make_ctrl_btn(ctrl_row, MDI_NEXT, f->ico_28, media_next_cb, ctx,
                                  &ctx->next_ico, &ctx->next_spin);

    int32_t bar_h = ui_S(sc, 4.0f);
    if (bar_h < 2) {
        bar_h = 2;
    }
    ctx->prog_track = lv_obj_create(ctx->content);
    lv_obj_remove_style_all(ctx->prog_track);
    lv_obj_set_pos(ctx->prog_track, pad_l, card_h - ui_S(sc, 14.0f));
    lv_obj_set_size(ctx->prog_track, text_w, bar_h);
    lv_obj_set_style_radius(ctx->prog_track, bar_h / 2, 0);
    lv_obj_set_style_bg_color(ctx->prog_track, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(ctx->prog_track, UI_OPA_TRACK, 0);
    ui_set_scrollable(ctx->prog_track, false);

    ctx->prog_fill = lv_obj_create(ctx->prog_track);
    lv_obj_remove_style_all(ctx->prog_fill);
    lv_obj_set_pos(ctx->prog_fill, 0, 0);
    lv_obj_set_size(ctx->prog_fill, 0, bar_h);
    lv_obj_set_style_radius(ctx->prog_fill, bar_h / 2, 0);
    lv_obj_set_style_bg_color(ctx->prog_fill, ui_color(UI_COL_TEXT), 0);
    lv_obj_set_style_bg_opa(ctx->prog_fill, LV_OPA_COVER, 0);
    ui_set_scrollable(ctx->prog_fill, false);

    if (m) {
        ui_card_media_update(obj, m);
    } else {
        lv_obj_set_hidden(obj, true);
    }
    return obj;
}

void ui_card_media_update(lv_obj_t *obj, const ui_media_t *m) {
    if (!obj || !m) {
        return;
    }
    media_ctx_t *ctx = (media_ctx_t *)lv_obj_get_user_data(obj);
    if (!ctx) {
        return;
    }

    float sc = ui_scale();
    int32_t card_h = ui_S(sc, 124.0f);

    if (!m->active) {
        ui_spinner_set_active(ctx->prev_spin, false, UI_COL_TEXT);
        ui_spinner_set_active(ctx->play_spin, false, UI_COL_TEXT);
        ui_spinner_set_active(ctx->next_spin, false, UI_COL_TEXT);
        lv_obj_set_hidden(obj, true);
        lv_obj_set_height(obj, 0);
        return;
    }

    lv_obj_set_hidden(obj, false);
    lv_obj_set_height(obj, card_h);

    if (m->has_art) {
        lv_obj_set_style_bg_color(obj, ui_color(m->tint), 0);
        lv_obj_set_style_bg_opa(obj, LV_OPA_COVER, 0);
    } else {
        lv_obj_set_style_bg_color(obj, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(obj, UI_OPA_CARD, 0);
    }

    media_sync_art(ctx, m);

    ui_set_label_text(ctx->title_lbl, m->title);
    ui_set_label_text(ctx->artist_lbl, m->artist);
    apply_media_btn(ctx->prev_btn, ctx->prev_ico, ctx->prev_spin, MDI_PREV, m->prev_action);
    apply_media_btn(ctx->play_btn, ctx->play_ico, ctx->play_spin,
                    m->playing ? MDI_PAUSE : MDI_PLAY, m->play_action);
    apply_media_btn(ctx->next_btn, ctx->next_ico, ctx->next_spin, MDI_NEXT, m->next_action);

    if (m->position >= 0.0f) {
        float pos = m->position;
        if (pos > 1.0f) {
            pos = 1.0f;
        }
        lv_obj_set_hidden(ctx->prog_track, false);
        lv_obj_set_width(ctx->prog_fill, (int32_t)lroundf((float)ctx->text_w * pos));
        lv_obj_set_style_bg_color(ctx->prog_fill,
                                  ui_color(m->playing ? UI_COL_TEXT : UI_COL_MUTED), 0);
    } else {
        lv_obj_set_hidden(ctx->prog_track, true);
    }
}
