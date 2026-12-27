#include "native_linux.h"
#include "_cgo_export.h"

#include <gio/gdesktopappinfo.h>
#include <gtk/gtk.h>
#include <stdlib.h>

enum { SELECTED, ICON, NAME, SOURCE, COLUMNS };

typedef struct {
    GtkWidget *dialog;
    GtkWidget *search;
    GtkListStore *rows;
    GtkTreeModel *filter;
    GtkWidget *loading;
    gboolean destroyed;
} Picker;

static const char *tr(gboolean zh, const char *en, const char *cn) {
    return zh ? cn : en;
}

static void free_picker(gpointer data) {
    Picker *picker = data;
    g_object_unref(picker->filter);
    g_object_unref(picker->rows);
    g_free(picker);
}

static void add_app(Picker *picker, const char *source, const char *name, GIcon *icon, gboolean select) {
    GtkTreeIter row;
    gboolean active = gtk_tree_model_get_iter_first(GTK_TREE_MODEL(picker->rows), &row);
    while (active) {
        g_autofree char *old = NULL;
        gtk_tree_model_get(GTK_TREE_MODEL(picker->rows), &row, SOURCE, &old, -1);
        if (g_strcmp0(old, source) == 0)
            break;
        active = gtk_tree_model_iter_next(GTK_TREE_MODEL(picker->rows), &row);
    }
    if (!active) gtk_list_store_append(picker->rows, &row);
    gtk_list_store_set(picker->rows, &row, NAME, name, SOURCE, source, ICON, icon, -1);
    if (select) gtk_list_store_set(picker->rows, &row, SELECTED, TRUE, -1);
}

static char *canonical_executable(const char *name) {
    g_autofree char *path = g_find_program_in_path(name);
    if (!path) return NULL;
    char *resolved = realpath(path, NULL);
    if (!resolved) return NULL;
    char *result = g_strdup(resolved);
    free(resolved);
    return result;
}

typedef struct {
    char *source;
    GAppInfo *app;
} InstalledApp;

static void free_app(gpointer data) {
    InstalledApp *item = data;
    g_free(item->source);
    g_object_unref(item->app);
    g_free(item);
}

static gboolean desktop_id_valid(const char *id) {
    return id && *id && strspn(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-") == strlen(id);
}

static char *desktop_source(GAppInfo *app) {
    if (G_IS_DESKTOP_APP_INFO(app)) {
        g_autofree char *flatpak = g_desktop_app_info_get_string(G_DESKTOP_APP_INFO(app), "X-Flatpak");
        if (desktop_id_valid(flatpak)) return g_strconcat("flatpak:", flatpak, NULL);
        g_autofree char *snap = g_desktop_app_info_get_string(G_DESKTOP_APP_INFO(app), "X-SnapInstanceName");
        if (desktop_id_valid(snap)) return g_strconcat("snap:", snap, NULL);
    }
    const char *exe = g_app_info_get_executable(app);
    if (!exe) return NULL;
    g_autofree char *base = g_path_get_basename(exe);
    if (g_str_equal(base, "env") || g_str_equal(base, "flatpak") || g_str_equal(base, "snap")) return NULL;
    return canonical_executable(exe);
}

static void discover(GTask *task, gpointer dialog, gpointer data, GCancellable *cancel) {
    GPtrArray *installed = g_ptr_array_new_with_free_func(free_app);
    GList *apps = g_app_info_get_all();
    for (GList *entry = apps; entry; entry = entry->next) {
        GAppInfo *app = entry->data;
        if (!g_app_info_should_show(app)) continue;
        char *source = desktop_source(app);
        if (!source || strchr(source, '\n')) {
            g_free(source);
            continue;
        }
        InstalledApp *item = g_new0(InstalledApp, 1);
        item->source = source;
        item->app = g_object_ref(app);
        g_ptr_array_add(installed, item);
    }
    g_list_free_full(apps, g_object_unref);
    g_task_return_pointer(task, installed, (GDestroyNotify)g_ptr_array_unref);
}

static void discovered(GObject *object, GAsyncResult *result, gpointer data) {
    GPtrArray *apps = g_task_propagate_pointer(G_TASK(result), NULL);
    Picker *picker = g_object_get_data(object, "picker");
    if (!picker->destroyed) {
        for (guint i = 0; i < apps->len; i++) {
            InstalledApp *item = g_ptr_array_index(apps, i);
            const char *name = g_app_info_get_display_name(item->app);
            GIcon *icon = g_app_info_get_icon(item->app);
            add_app(picker, item->source, name, icon, FALSE);
            if (!g_path_is_absolute(item->source)) continue;
            // Older versions stored executable names. Label those entries
            // without changing the saved exclusion's scope.
            g_autofree char *base = g_path_get_basename(item->source);
            GtkTreeIter row;
            gboolean valid = gtk_tree_model_get_iter_first(GTK_TREE_MODEL(picker->rows), &row);
            while (valid) {
                g_autofree char *key = NULL;
                gtk_tree_model_get(GTK_TREE_MODEL(picker->rows), &row, SOURCE, &key, -1);
                if (g_ascii_strcasecmp(key, base) == 0)
                    gtk_list_store_set(picker->rows, &row, NAME, name, ICON, icon, -1);
                valid = gtk_tree_model_iter_next(GTK_TREE_MODEL(picker->rows), &row);
            }
        }
        gtk_tree_sortable_set_sort_column_id(GTK_TREE_SORTABLE(picker->rows), NAME, GTK_SORT_ASCENDING);
        gtk_widget_hide(picker->loading);
    }
    g_ptr_array_unref(apps);
}

static gboolean match_row(GtkTreeModel *model, GtkTreeIter *row, gpointer data) {
    Picker *picker = data;
    const char *query = gtk_entry_get_text(GTK_ENTRY(picker->search));
    if (!*query) return TRUE;
    g_autofree char *name = NULL, *source = NULL;
    gtk_tree_model_get(model, row, NAME, &name, SOURCE, &source, -1);
    g_autofree char *needle = g_utf8_casefold(query, -1);
    g_autofree char *friendly = name ? g_utf8_casefold(name, -1) : NULL;
    g_autofree char *key = source ? g_utf8_casefold(source, -1) : NULL;
    return (friendly && strstr(friendly, needle)) || (key && strstr(key, needle));
}

static void search_changed(GtkSearchEntry *search, gpointer data) {
    Picker *picker = data;
    gtk_tree_model_filter_refilter(GTK_TREE_MODEL_FILTER(picker->filter));
}

static void toggle(GtkCellRendererToggle *cell, char *path, gpointer data) {
    Picker *picker = data;
    GtkTreeIter filtered, row;
    if (!gtk_tree_model_get_iter_from_string(picker->filter, &filtered, path)) return;
    gtk_tree_model_filter_convert_iter_to_child_iter(GTK_TREE_MODEL_FILTER(picker->filter), &row, &filtered);
    gboolean selected;
    gtk_tree_model_get(GTK_TREE_MODEL(picker->rows), &row, SELECTED, &selected, -1);
    gtk_list_store_set(picker->rows, &row, SELECTED, !selected, -1);
}

static void choose_file(Picker *picker, gboolean zh) {
    GtkWidget *file = gtk_file_chooser_dialog_new(tr(zh, "Choose an executable", "选择可执行文件"),
        GTK_WINDOW(picker->dialog), GTK_FILE_CHOOSER_ACTION_OPEN, tr(zh, "Cancel", "取消"),
        GTK_RESPONSE_CANCEL, tr(zh, "Choose", "选择"), GTK_RESPONSE_ACCEPT, NULL);
    gtk_file_chooser_set_current_folder(GTK_FILE_CHOOSER(file), "/usr/bin");
    if (gtk_dialog_run(GTK_DIALOG(file)) == GTK_RESPONSE_ACCEPT) {
        g_autofree char *path = gtk_file_chooser_get_filename(GTK_FILE_CHOOSER(file));
        g_autofree char *source = path ? canonical_executable(path) : NULL;
        if (source && !strchr(source, '\n')) {
            g_autofree char *name = g_path_get_basename(path);
            GIcon *icon = g_themed_icon_new("application-x-executable");
            add_app(picker, source, name, icon, TRUE);
            g_object_unref(icon);
            gtk_entry_set_text(GTK_ENTRY(picker->search), "");
        }
    }
    gtk_widget_destroy(file);
}

static void response(GtkDialog *dialog, int action, gpointer data) {
    Picker *picker = g_object_get_data(G_OBJECT(dialog), "picker");
    if (action == 1) {
        choose_file(picker, GPOINTER_TO_INT(data));
        return;
    }
    if (action == GTK_RESPONSE_ACCEPT) {
        GString *saved = g_string_new(NULL);
        GtkTreeIter row;
        gboolean valid = gtk_tree_model_get_iter_first(GTK_TREE_MODEL(picker->rows), &row);
        while (valid) {
            gboolean selected;
            g_autofree char *source = NULL;
            gtk_tree_model_get(GTK_TREE_MODEL(picker->rows), &row, SELECTED, &selected, SOURCE, &source, -1);
            if (selected) g_string_append_printf(saved, "%s\n", source);
            valid = gtk_tree_model_iter_next(GTK_TREE_MODEL(picker->rows), &row);
        }
        gboolean ok = pdGoAction(PD_EXCLUDED, 0, saved->str);
        g_string_free(saved, TRUE);
        if (!ok) return;
    }
    gtk_widget_destroy(GTK_WIDGET(dialog));
}

static void destroy(GtkWidget *dialog, gpointer data) {
    Picker *picker = g_object_get_data(G_OBJECT(dialog), "picker");
    picker->destroyed = TRUE;
}

void pd_linux_picker(void *parent, int zh, const char *excluded) {
    Picker *picker = g_new0(Picker, 1);
    picker->dialog = gtk_dialog_new_with_buttons(tr(zh, "Excluded Applications", "排除应用"),
        GTK_WINDOW(parent), GTK_DIALOG_MODAL | GTK_DIALOG_DESTROY_WITH_PARENT,
        tr(zh, "Choose executable…", "选择可执行文件…"), 1, tr(zh, "Cancel", "取消"),
        GTK_RESPONSE_CANCEL, tr(zh, "Save", "保存"), GTK_RESPONSE_ACCEPT, NULL);
    g_object_set_data_full(G_OBJECT(picker->dialog), "picker", picker, free_picker);
    g_signal_connect(picker->dialog, "destroy", G_CALLBACK(destroy), NULL);
    g_signal_connect(picker->dialog, "response", G_CALLBACK(response), GINT_TO_POINTER(zh));
    gtk_window_set_default_size(GTK_WINDOW(picker->dialog), 580, 455);
    gtk_window_set_icon_name(GTK_WINDOW(picker->dialog), "plaindrop");
    GtkWidget *content = gtk_dialog_get_content_area(GTK_DIALOG(picker->dialog));
    gtk_container_set_border_width(GTK_CONTAINER(content), 12);
    gtk_box_set_spacing(GTK_BOX(content), 8);
    picker->search = gtk_search_entry_new();
    gtk_entry_set_placeholder_text(GTK_ENTRY(picker->search), tr(zh, "Search applications", "搜索应用"));
    gtk_box_pack_start(GTK_BOX(content), picker->search, FALSE, FALSE, 0);
    picker->rows = gtk_list_store_new(COLUMNS, G_TYPE_BOOLEAN, G_TYPE_ICON, G_TYPE_STRING, G_TYPE_STRING);
    gchar **entries = g_strsplit(excluded, "\n", -1);
    for (gchar **entry = entries; *entry; ++entry) {
        if (**entry) add_app(picker, *entry, *entry, NULL, TRUE);
    }
    g_strfreev(entries);
    picker->filter = gtk_tree_model_filter_new(GTK_TREE_MODEL(picker->rows), NULL);
    gtk_tree_model_filter_set_visible_func(GTK_TREE_MODEL_FILTER(picker->filter), match_row, picker, NULL);
    g_signal_connect(picker->search, "search-changed", G_CALLBACK(search_changed), picker);

    GtkWidget *table = gtk_tree_view_new_with_model(picker->filter);
    GtkCellRenderer *check = gtk_cell_renderer_toggle_new();
    g_signal_connect(check, "toggled", G_CALLBACK(toggle), picker);
    gtk_tree_view_insert_column_with_attributes(GTK_TREE_VIEW(table), -1, "", check, "active", SELECTED, NULL);
    gtk_tree_view_insert_column_with_attributes(GTK_TREE_VIEW(table), -1, "",
        gtk_cell_renderer_pixbuf_new(), "gicon", ICON, NULL);
    gtk_tree_view_insert_column_with_attributes(GTK_TREE_VIEW(table), -1, tr(zh, "Application", "应用"),
        gtk_cell_renderer_text_new(), "text", NAME, NULL);
    gtk_tree_view_insert_column_with_attributes(GTK_TREE_VIEW(table), -1, tr(zh, "Source", "来源"),
        gtk_cell_renderer_text_new(), "text", SOURCE, NULL);
    GtkWidget *scroll = gtk_scrolled_window_new(NULL, NULL);
    gtk_container_add(GTK_CONTAINER(scroll), table);
    gtk_box_pack_start(GTK_BOX(content), scroll, TRUE, TRUE, 0);
    picker->loading = gtk_label_new(tr(zh, "Finding applications…", "正在查找应用…"));
    gtk_label_set_xalign(GTK_LABEL(picker->loading), 0);
    gtk_box_pack_start(GTK_BOX(content), picker->loading, FALSE, FALSE, 0);
    gtk_widget_show_all(picker->dialog);

    GTask *task = g_task_new(picker->dialog, NULL, discovered, NULL);
    g_task_run_in_thread(task, discover);
    g_object_unref(task);
}
