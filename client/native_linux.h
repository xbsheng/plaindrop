#pragma once

#include <stddef.h>

enum { PD_AUTO, PD_SKIP, PD_URLS, PD_EXCLUDED, PD_LANGUAGE };

int pd_run(const char *argument);
void pd_sync(int automatic, int skip, int urls, int language, const char *excluded);
void pd_settings_error(void);

void pd_linux_picker(void *parent, int zh, const char *excluded);

int pd_x11_start(void);
void pd_x11_stop(void);
void pd_x11_clean(void);
int pd_html_safe(const char *data, size_t size);
int pd_source_safe(const char *source);
