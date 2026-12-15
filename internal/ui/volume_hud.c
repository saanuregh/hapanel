#include "ui_internal.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct {
    lv_obj_t *hud;
    lv_obj_t *icon_lbl;
    lv_obj_t *fill;
    lv_obj_t *night_lbl;
    lv_obj_t *pct_lbl;
    bool fading_out;
} volume_hud_ctx_t;

static void hud_opa_exec_cb(void *obj, int32_t v) {
    lv_obj_set_style_opa((lv_obj_t *)obj, (lv_opa_t)v, 0);
}

static void hud_ty_exec_cb(void *obj, int32_t v) {
    lv_obj_set_style_translate_y((lv_obj_t *)obj, v, 0);
}

static void hud_hide_done_cb(lv_anim_t *a) {
    lv_obj_t *hud = (lv_obj_t *)a->var;
    if (!hud) {
        return;
    }
    volume_hud_ctx_t *ctx = (volume_hud_ctx_t *)lv_obj_get_user_data(hud);
    if (ctx) {
        ctx->fading_out = false;
    }
    lv_obj_set_hidden(hud, true);
    lv_obj_set_style_translate_y(hud, 0, 0);
    lv_obj_set_style_opa(hud, LV_OPA_TRANSP, 0);
}

static void hud_delete_cb(lv_event_t *e) {
    volume_hud_ctx_t *ctx = (volume_hud_ctx_t *)lv_event_get_user_data(e);
    free(ctx);
}

static void apply_hud_contents(volume_hud_ctx_t *ctx, int vol, bool night_muted) {
    lv_obj_set_style_border_color(ctx->hud, ui_color(night_muted ? UI_COL_WARN : UI_COL_BRIGHT), 0);
    lv_obj_set_style_border_opa(ctx->hud, night_muted ? 102 : UI_OPA_BORDER, 0);

    ui_set_label_text(ctx->icon_lbl, ui_volume_glyph(vol, night_muted));
    lv_obj_set_style_text_color(ctx->icon_lbl, ui_color(ui_volume_icon_color(vol, night_muted)), 0);

    lv_obj_set_style_bg_color(ctx->fill, ui_color(night_muted ? UI_COL_WARN : UI_COL_PRIMARY), 0);
    lv_obj_set_style_bg_opa(ctx->fill, night_muted ? 160 : LV_OPA_COVER, 0);
    lv_obj_set_width(ctx->fill, LV_PCT(vol));
    lv_obj_set_hidden(ctx->fill, vol <= 0);

    lv_obj_set_hidden(ctx->night_lbl, !night_muted);

    char buf[16];
    snprintf(buf, sizeof(buf), "%d%%", vol);
    ui_set_label_text(ctx->pct_lbl, buf);
    ui_rgb_t pct_col = night_muted ? UI_COL_WARN : (vol > 0 ? UI_COL_TEXT : UI_COL_MUTED);
    lv_obj_set_style_text_color(ctx->pct_lbl, ui_color(pct_col), 0);
}

lv_obj_t *ui_volume_hud_create(lv_obj_t *parent) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();

    lv_obj_t *hud = lv_obj_create(parent);
    lv_obj_remove_style_all(hud);
    lv_obj_set_size(hud, ui_S(sc, 252.0f), ui_S(sc, 44.0f));
    lv_obj_set_clickable(hud, false);
    ui_set_scrollable(hud, false);
    lv_obj_set_style_radius(hud, ui_S(sc, 22.0f), 0);
    lv_obj_set_style_bg_color(hud, ui_color(UI_COL_SHEET), 0);
    lv_obj_set_style_bg_opa(hud, 242, 0);
    lv_obj_set_style_border_width(hud, (int32_t)fmaxf(1.0f, sc), 0);
    lv_obj_set_style_border_color(hud, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_border_opa(hud, UI_OPA_BORDER, 0);
    lv_obj_set_style_pad_hor(hud, ui_S(sc, 14.0f), 0);
    lv_obj_set_style_pad_column(hud, ui_S(sc, 10.0f), 0);
    lv_obj_set_layout(hud, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hud, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hud, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);

    volume_hud_ctx_t *ctx = (volume_hud_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return hud;
    }
    ctx->hud = hud;

    ctx->icon_lbl = ui_make_label(hud, UI_MDI_VOL_OFF, f->ico_20, UI_COL_MUTED);
    lv_obj_set_clickable(ctx->icon_lbl, false);

    int32_t track_h = ui_S(sc, 6.0f);
    if (track_h < 2) track_h = 2;
    int32_t track_r = ui_S(sc, 3.0f);
    if (track_r < 1) track_r = 1;

    lv_obj_t *track = lv_obj_create(hud);
    lv_obj_remove_style_all(track);
    lv_obj_set_height(track, track_h);
    lv_obj_set_flex_grow(track, 1);
    lv_obj_set_style_radius(track, track_r, 0);
    lv_obj_set_style_bg_color(track, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(track, UI_OPA_TRACK, 0);
    lv_obj_set_clickable(track, false);
    ui_set_scrollable(track, false);

    ctx->fill = lv_obj_create(track);
    lv_obj_remove_style_all(ctx->fill);
    lv_obj_set_size(ctx->fill, 0, track_h);
    lv_obj_set_pos(ctx->fill, 0, 0);
    lv_obj_set_style_radius(ctx->fill, track_r, 0);
    lv_obj_set_style_bg_color(ctx->fill, ui_color(UI_COL_PRIMARY), 0);
    lv_obj_set_style_bg_opa(ctx->fill, LV_OPA_COVER, 0);
    lv_obj_set_clickable(ctx->fill, false);
    ui_set_scrollable(ctx->fill, false);
    lv_obj_set_hidden(ctx->fill, true);

    ctx->night_lbl = ui_make_label(hud, UI_MDI_NIGHT, f->ico_15, UI_COL_WARN);
    lv_obj_set_clickable(ctx->night_lbl, false);
    lv_obj_set_hidden(ctx->night_lbl, true);

    ctx->pct_lbl = ui_make_label(hud, "0%", f->label_sb, UI_COL_TEXT);
    lv_obj_set_width(ctx->pct_lbl, ui_S(sc, 38.0f));
    lv_obj_set_style_text_align(ctx->pct_lbl, LV_TEXT_ALIGN_RIGHT, 0);
    lv_obj_set_clickable(ctx->pct_lbl, false);

    lv_obj_set_user_data(hud, ctx);
    lv_obj_add_event_cb(hud, hud_delete_cb, LV_EVENT_DELETE, ctx);

    ui_volume_hud_set_status_offset(hud, false);
    lv_obj_set_style_opa(hud, LV_OPA_TRANSP, 0);
    lv_obj_set_style_translate_y(hud, 0, 0);
    lv_obj_set_hidden(hud, true);
    return hud;
}

void ui_volume_hud_set_status_offset(lv_obj_t *hud, bool status_visible) {
    if (!hud) {
        return;
    }
    float sc = ui_scale();
    int32_t strip_h = ui_S(sc, UI_STRIP_LOGICAL);
    int32_t y = strip_h + ui_S(sc, status_visible ? 42.0f : 8.0f);
    lv_obj_align(hud, LV_ALIGN_TOP_MID, 0, y);
}

void ui_volume_hud_set(lv_obj_t *hud, bool visible, int volume, bool night_muted) {
    if (!hud) {
        return;
    }
    volume_hud_ctx_t *ctx = (volume_hud_ctx_t *)lv_obj_get_user_data(hud);
    if (!ctx) {
        return;
    }
    int vol = ui_clamp_volume(volume);

    if (visible) {
        apply_hud_contents(ctx, vol, night_muted);
        bool enter = lv_obj_is_hidden(hud) || ctx->fading_out;
        lv_anim_delete(hud, NULL);
        ctx->fading_out = false;
        if (enter) {
            int32_t start_ty = -ui_S(ui_scale(), 8.0f);
            lv_obj_set_hidden(hud, false);
            lv_obj_set_style_opa(hud, LV_OPA_TRANSP, 0);
            lv_obj_set_style_translate_y(hud, start_ty, 0);
            ui_start_ease_anim(hud, hud_opa_exec_cb, LV_OPA_TRANSP, LV_OPA_COVER, 140);
            ui_start_ease_anim(hud, hud_ty_exec_cb, start_ty, 0, 140);
        } else {
            lv_obj_set_style_opa(hud, LV_OPA_COVER, 0);
            lv_obj_set_style_translate_y(hud, 0, 0);
        }
        return;
    }

    if (lv_obj_is_hidden(hud) || ctx->fading_out) {
        return;
    }
    lv_opa_t cur_opa = lv_obj_get_style_opa(hud, 0);
    lv_anim_delete(hud, NULL);
    if (cur_opa == LV_OPA_TRANSP) {
        ctx->fading_out = false;
        lv_obj_set_hidden(hud, true);
        lv_obj_set_style_translate_y(hud, 0, 0);
        return;
    }
    ctx->fading_out = true;
    lv_anim_t a;
    lv_anim_init(&a);
    lv_anim_set_var(&a, hud);
    lv_anim_set_exec_cb(&a, hud_opa_exec_cb);
    lv_anim_set_values(&a, (int32_t)cur_opa, LV_OPA_TRANSP);
    lv_anim_set_duration(&a, 150);
    lv_anim_set_path_cb(&a, lv_anim_path_ease_out);
    lv_anim_set_completed_cb(&a, hud_hide_done_cb);
    lv_anim_start(&a);
}
