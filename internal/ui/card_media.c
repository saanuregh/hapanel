#include "ui_internal.h"

lv_obj_t *ui_card_media_create(lv_obj_t *parent, int page, int section, int card,
                               int32_t width, const ui_media_t *m) {
    (void)page; (void)section; (void)card;
    lv_obj_t *obj = ui_make_card(parent, width, (m && m->active) ? ui_S(ui_scale(), 110.0f) : 0);
    if (!m || !m->active) {
        lv_obj_set_hidden(obj, true);
    }
    return obj;
}

void ui_card_media_update(lv_obj_t *obj, const ui_media_t *m) {
    if (!obj || !m) return;
    if (m->active) {
        lv_obj_set_hidden(obj, false);
        lv_obj_set_height(obj, ui_S(ui_scale(), 110.0f));
    } else {
        lv_obj_set_hidden(obj, true);
        lv_obj_set_height(obj, 0);
    }
}
