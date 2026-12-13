#include "ui_internal.h"

lv_obj_t *ui_card_weather_create(lv_obj_t *parent, int page, int section, int card,
                                 int32_t width, const ui_weather_t *w) {
    (void)page; (void)section; (void)card;
    lv_obj_t *obj = ui_make_card(parent, width, ui_S(ui_scale(), 150.0f));
    lv_obj_t *lbl = ui_make_label(obj, w ? w->condition : "", ui_fonts()->value_sb, UI_COL_BRIGHT);
    lv_obj_set_pos(lbl, ui_S(ui_scale(), 14.0f), ui_S(ui_scale(), 12.0f));
    lv_obj_set_user_data(obj, lbl);
    return obj;
}

void ui_card_weather_update(lv_obj_t *obj, const ui_weather_t *w) {
    if (!obj || !w) return;
    ui_set_label_text((lv_obj_t *)lv_obj_get_user_data(obj), w->condition);
}
