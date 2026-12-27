#import <AppKit/AppKit.h>

NSString *pd_label(NSString *english, NSString *chinese);
void pd_show_settings(void);
void pd_sync_settings(int automatic, int links, int language);
void pd_preview_settings(const char *directory);
