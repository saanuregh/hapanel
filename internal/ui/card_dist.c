#include "ui_internal.h"

lv_obj_t *ui_card_dist_create(lv_obj_t *parent, int page, int section, int card,
                              int32_t width, const ui_dist_t *d) {
    (void)page; (void)section; (void)card; (void)d;
    return ui_make_card(parent, width, ui_S(ui_scale(), 88.0f));
}

void ui_card_dist_update(lv_obj_t *obj, const ui_dist_t *d) {
    (void)obj; (void)d;
}
