#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import "settings_darwin.h"
#import "_cgo_export.h"

static int preferredLanguage;
static BOOL automatic, cleanLinks;

NSString *pd_label(NSString *english, NSString *chinese) {
    BOOL localized = preferredLanguage == 1 ||
        (preferredLanguage == 0 && [NSLocale.preferredLanguages.firstObject hasPrefix:@"zh"]);
    return localized ? chinese : english;
}
#define L pd_label

@interface PDInstalledApp : NSObject
@property(nonatomic, copy) NSString *identifier;
@property(nonatomic, copy) NSString *name;
@property(nonatomic, strong) NSURL *url;
@end
@implementation PDInstalledApp
@end

static PDInstalledApp *applicationAtURL(NSURL *url) {
    NSBundle *bundle = [NSBundle bundleWithURL:url];
    NSString *identifier = bundle.bundleIdentifier.lowercaseString;
    if (!identifier.length || [identifier containsString:@"\n"] || ![bundle.infoDictionary[@"CFBundlePackageType"] isEqual:@"APPL"]) return nil;
    PDInstalledApp *item = [PDInstalledApp new];
    item.identifier = identifier;
    for (NSString *key in @[@"CFBundleDisplayName", @"CFBundleName"]) {
        id candidate = [bundle objectForInfoDictionaryKey:key];
        if ([candidate isKindOfClass:NSString.class] && [candidate length]) {
            item.name = candidate;
            break;
        }
    }
    if (!item.name) item.name = url.lastPathComponent.stringByDeletingPathExtension;
    item.url = url;
    return item;
}

static NSArray<PDInstalledApp *> *applications(NSArray<NSString *> *roots) {
    NSMutableArray *items = [NSMutableArray array];
    NSFileManager *manager = [NSFileManager new];
    for (NSString *root in roots) {
        NSDirectoryEnumerator *enumerator = [manager enumeratorAtURL:[NSURL fileURLWithPath:root]
            includingPropertiesForKeys:nil options:NSDirectoryEnumerationSkipsHiddenFiles errorHandler:nil];
        for (NSURL *url in enumerator) {
            if ([url.pathExtension.lowercaseString isEqual:@"app"]) {
                [enumerator skipDescendants];
                PDInstalledApp *item = applicationAtURL(url);
                if (item) [items addObject:item];
            }
        }
    }
    return items;
}

@interface PDSettingsContent : NSView
@end
@implementation PDSettingsContent
- (void)drawRect:(NSRect)dirtyRect {
    [NSColor.windowBackgroundColor setFill];
    NSRectFill(dirtyRect);
}
@end

static NSImage *applicationIcon(NSURL *url) {
    NSBundle *bundle = [NSBundle bundleWithURL:url];
    NSString *name = bundle.infoDictionary[@"CFBundleIconFile"];
    if ([name isKindOfClass:NSString.class] && name.length) {
        NSString *resource = [bundle pathForResource:name.stringByDeletingPathExtension
            ofType:name.pathExtension.length ? name.pathExtension : @"icns"];
        if (resource) {
            NSImage *image = [[NSImage alloc] initWithContentsOfFile:resource];
            if (image) return image;
        }
    }
    return [NSWorkspace.sharedWorkspace iconForFile:url.path];
}

@interface PDSettings : NSWindowController <NSTableViewDataSource, NSTableViewDelegate, NSTabViewDelegate, NSSearchFieldDelegate, NSWindowDelegate>
@property(nonatomic, strong) NSTabView *tabs;
@property(nonatomic, strong) NSSegmentedControl *navigation;
@property(nonatomic, strong) NSSearchField *search;
@property(nonatomic, strong) NSTableView *table;
@property(nonatomic, strong) NSPopUpButton *language;
@property(nonatomic, strong) NSTextField *languageLabel;
@property(nonatomic, strong) NSButton *autoButton;
@property(nonatomic, strong) NSButton *linksButton;
@property(nonatomic, strong) NSButton *browse;
@property(nonatomic, strong) NSButton *cancel;
@property(nonatomic, strong) NSButton *save;
@property(nonatomic, strong) NSTextField *hint;
@property(nonatomic, strong) NSMutableDictionary<NSString *, PDInstalledApp *> *catalog;
@property(nonatomic, strong) NSMutableSet<NSString *> *selected;
@property(nonatomic, copy) NSArray<PDInstalledApp *> *visible;
@property(nonatomic) BOOL loading;
@property(nonatomic) BOOL fixture;
- (void)sync;
@end

static PDSettings *settings;

static NSStackView *stack(NSArray<NSView *> *views, NSLayoutConstraintOrientation orientation) {
    NSStackView *view = [NSStackView stackViewWithViews:views];
    view.orientation = (NSUserInterfaceLayoutOrientation)orientation;
    view.spacing = 12;
    return view;
}

static void fill(NSView *parent, NSView *child, CGFloat padding) {
    child.translatesAutoresizingMaskIntoConstraints = NO;
    [parent addSubview:child];
    [NSLayoutConstraint activateConstraints:@[
        [child.leadingAnchor constraintEqualToAnchor:parent.leadingAnchor constant:padding],
        [child.trailingAnchor constraintEqualToAnchor:parent.trailingAnchor constant:-padding],
        [child.topAnchor constraintEqualToAnchor:parent.topAnchor constant:padding],
        [child.bottomAnchor constraintEqualToAnchor:parent.bottomAnchor constant:-padding]]];
}

@implementation PDSettings

- (instancetype)init {
    NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 590, 290)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    self = [super initWithWindow:window];
    if (!self) return nil;
    window.minSize = NSMakeSize(490, 310);
    window.delegate = self;
    window.contentView = [[PDSettingsContent alloc] initWithFrame:window.contentView.bounds];
    [window center];
    self.catalog = [NSMutableDictionary dictionary];
    [self restoreSelection];

    self.autoButton = [NSButton checkboxWithTitle:@"" target:self action:@selector(change:)];
    self.autoButton.tag = 1;
    self.linksButton = [NSButton checkboxWithTitle:@"" target:self action:@selector(change:)];
    self.linksButton.tag = 3;
    self.language = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
    self.languageLabel = [NSTextField labelWithString:@""];
    self.language.target = self;
    self.language.action = @selector(changeLanguage:);
    NSImageView *icon = [NSImageView imageViewWithImage:NSApp.applicationIconImage];
    [icon.widthAnchor constraintEqualToConstant:56].active = YES;
    [icon.heightAnchor constraintEqualToConstant:56].active = YES;
    NSTextField *brand = [NSTextField labelWithString:@"PlainDrop"];
    brand.font = [NSFont systemFontOfSize:22 weight:NSFontWeightSemibold];
    NSStackView *general = stack(@[stack(@[icon, brand], NSLayoutConstraintOrientationHorizontal),
        stack(@[self.languageLabel, self.language], NSLayoutConstraintOrientationHorizontal),
        self.autoButton, self.linksButton], NSLayoutConstraintOrientationVertical);
    general.alignment = NSLayoutAttributeLeading;
    NSView *generalPage = [NSView new];
    general.translatesAutoresizingMaskIntoConstraints = NO;
    [generalPage addSubview:general];
    [NSLayoutConstraint activateConstraints:@[
        [general.leadingAnchor constraintEqualToAnchor:generalPage.leadingAnchor constant:20],
        [general.topAnchor constraintEqualToAnchor:generalPage.topAnchor constant:20]]];

    self.search = [[NSSearchField alloc] initWithFrame:NSZeroRect];
    self.search.delegate = self;
    self.hint = [NSTextField labelWithString:@""];
    self.hint.textColor = NSColor.secondaryLabelColor;
    self.table = [[NSTableView alloc] initWithFrame:NSZeroRect];
    [self.table addTableColumn:[[NSTableColumn alloc] initWithIdentifier:@"app"]];
    self.table.headerView = nil;
    self.table.rowHeight = 45;
    self.table.usesAlternatingRowBackgroundColors = YES;
    self.table.columnAutoresizingStyle = NSTableViewUniformColumnAutoresizingStyle;
    self.table.delegate = self;
    self.table.dataSource = self;
    NSScrollView *scroll = [[NSScrollView alloc] initWithFrame:NSZeroRect];
    scroll.hasVerticalScroller = YES;
    scroll.borderType = NSBezelBorder;
    scroll.documentView = self.table;
    [scroll.heightAnchor constraintGreaterThanOrEqualToConstant:120].active = YES;
    [scroll setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];

    self.browse = [NSButton buttonWithTitle:@"" target:self action:@selector(choose:)];
    self.cancel = [NSButton buttonWithTitle:@"" target:self action:@selector(cancel:)];
    self.save = [NSButton buttonWithTitle:@"" target:self action:@selector(save:)];
    self.save.bezelStyle = NSBezelStyleRounded;
    NSView *spacer = [NSView new];
    [spacer setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSStackView *buttons = stack(@[self.browse, spacer, self.cancel, self.save], NSLayoutConstraintOrientationHorizontal);
    NSStackView *exclusions = stack(@[self.search, scroll, self.hint, buttons], NSLayoutConstraintOrientationVertical);
    exclusions.alignment = NSLayoutAttributeLeading;
    for (NSView *control in @[self.search, scroll, buttons]) {
        [control.widthAnchor constraintEqualToAnchor:exclusions.widthAnchor].active = YES;
    }
    NSView *exclusionsPage = [NSView new];
    fill(exclusionsPage, exclusions, 14);

    self.tabs = [[NSTabView alloc] initWithFrame:NSZeroRect];
    self.tabs.delegate = self;
    self.tabs.tabViewType = NSNoTabsNoBorder;
    for (NSView *page in @[generalPage, exclusionsPage]) {
        NSTabViewItem *tab = [[NSTabViewItem alloc] initWithIdentifier:page];
        tab.view = page;
        [self.tabs addTabViewItem:tab];
    }
    self.navigation = [NSSegmentedControl segmentedControlWithLabels:@[@"", @""]
        trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(changePage:)];
    self.navigation.segmentStyle = NSSegmentStyleRounded;
    self.navigation.selectedSegment = 0;
    NSStackView *layout = stack(@[self.navigation, self.tabs], NSLayoutConstraintOrientationVertical);
    layout.alignment = NSLayoutAttributeCenterX;
    [self.tabs.widthAnchor constraintEqualToAnchor:layout.widthAnchor].active = YES;
    fill(window.contentView, layout, 14);
    [self sync];
    return self;
}

- (void)restoreSelection {
    char *value = pd_exclusions();
    NSArray *stored = [[NSString stringWithUTF8String:value] componentsSeparatedByString:@"\n"];
    free(value);
    self.selected = [NSMutableSet set];
    for (NSString *entry in stored) {
        if (!entry.length) continue;
        NSString *key = entry.lowercaseString;
        [self.selected addObject:key];
        if (self.catalog[key]) continue;
        PDInstalledApp *item = [PDInstalledApp new];
        item.identifier = key;
        item.name = entry;
        self.catalog[key] = item;
    }
}

- (void)changePage:(NSSegmentedControl *)sender {
    [self showPage:sender.selectedSegment];
}

- (void)showPage:(NSInteger)page {
    self.navigation.selectedSegment = page;
    [self.tabs selectTabViewItemAtIndex:page];
    NSRect frame = self.window.frame;
    CGFloat height = page ? 490 : 315;
    frame.origin.y += frame.size.height - height;
    frame.size.height = height;
    self.window.minSize = NSMakeSize(490, height);
    [self.window setFrame:frame display:YES animate:self.window.isVisible];
}

- (void)tabView:(NSTabView *)tabs didSelectTabViewItem:(NSTabViewItem *)tab {
    if (self.fixture || tab != tabs.tabViewItems.lastObject || tabs.numberOfTabViewItems != 2 || self.loading) return;
    self.loading = YES;
    [self refresh];
    NSArray *running = NSWorkspace.sharedWorkspace.runningApplications;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
        NSArray *roots = @[@"/Applications", @"/System/Applications", @"/System/Library/CoreServices/Applications",
            [NSHomeDirectory() stringByAppendingPathComponent:@"Applications"]];
        NSMutableArray *items = [applications(roots) mutableCopy];
        for (NSRunningApplication *application in running) {
            if (!application.bundleURL) continue;
            PDInstalledApp *item = applicationAtURL(application.bundleURL);
            if (item) [items addObject:item];
        }
        dispatch_async(dispatch_get_main_queue(), ^{
            self.loading = NO;
            for (PDInstalledApp *item in items.reverseObjectEnumerator) self.catalog[item.identifier] = item;
            [self refresh];
        });
    });
}

- (void)sync {
    self.window.title = L(@"PlainDrop Settings", @"PlainDrop 设置");
    [self.navigation setLabel:L(@"General", @"常规") forSegment:0];
    [self.navigation setLabel:L(@"Excluded Apps", @"排除应用") forSegment:1];
    self.autoButton.title = L(@"Clean automatically", @"自动清理");
    self.autoButton.state = automatic;
    self.linksButton.title = L(@"Remove link tracking parameters", @"移除链接追踪参数");
    self.linksButton.state = cleanLinks;
    self.languageLabel.stringValue = L(@"Language", @"语言");
    self.language.accessibilityLabel = self.languageLabel.stringValue;
    [self.language removeAllItems];
    [self.language addItemsWithTitles:@[L(@"Follow System", @"跟随系统"), @"简体中文", @"English"]];
    [self.language selectItemAtIndex:preferredLanguage];
    self.search.placeholderString = L(@"Search applications", @"搜索应用");
    self.browse.title = L(@"Choose Application…", @"选择应用…");
    self.cancel.title = L(@"Cancel", @"取消");
    self.save.title = L(@"Save", @"保存");
    [self refresh];
}

- (void)refresh {
    NSString *query = self.search.stringValue;
    NSMutableArray *matches = [NSMutableArray array];
    for (PDInstalledApp *item in self.catalog.allValues) {
        if (!item.url && ![self.selected containsObject:item.identifier]) continue;
        if (!query.length || [item.name localizedCaseInsensitiveContainsString:query] ||
            [item.identifier localizedCaseInsensitiveContainsString:query] ||
            [item.url.path localizedCaseInsensitiveContainsString:query]) [matches addObject:item];
    }
    [matches sortUsingComparator:^NSComparisonResult(PDInstalledApp *a, PDInstalledApp *b) {
        NSComparisonResult byName = [a.name localizedStandardCompare:b.name];
        return byName == NSOrderedSame ? [a.identifier compare:b.identifier] : byName;
    }];
    self.visible = matches;
    [self.table reloadData];
    [self updateCount];
}

- (void)updateCount {
    self.hint.stringValue = self.loading ? L(@"Finding applications…", @"正在查找应用…") :
        [NSString stringWithFormat:L(@"%lu selected", @"已选 %lu 个应用"), (unsigned long)self.selected.count];
}

- (NSInteger)numberOfRowsInTableView:(NSTableView *)table { return self.visible.count; }

- (NSView *)tableView:(NSTableView *)table viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
    PDInstalledApp *item = self.visible[row];
    NSButton *check = [NSButton checkboxWithTitle:@"" target:self action:@selector(selectApp:)];
    check.tag = row;
    check.state = [self.selected containsObject:item.identifier];
    check.accessibilityLabel = item.name;
    NSImage *image = item.url ? applicationIcon(item.url) : [NSImage imageWithSystemSymbolName:@"app.dashed" accessibilityDescription:nil];
    NSImageView *icon = [NSImageView imageViewWithImage:image];
    [icon.widthAnchor constraintEqualToConstant:28].active = YES;
    [icon.heightAnchor constraintEqualToConstant:28].active = YES;
    NSTextField *name = [NSTextField labelWithString:item.name];
    NSString *subtitle = item.url ? item.url.path.stringByAbbreviatingWithTildeInPath : L(@"Application unavailable", @"找不到应用");
    if (self.fixture && item.url) subtitle = item.url.lastPathComponent;
    NSTextField *detail = [NSTextField labelWithString:subtitle];
    name.lineBreakMode = NSLineBreakByTruncatingTail;
    detail.lineBreakMode = NSLineBreakByTruncatingMiddle;
    detail.font = [NSFont systemFontOfSize:11];
    detail.textColor = NSColor.secondaryLabelColor;
    NSStackView *names = stack(@[name, detail], NSLayoutConstraintOrientationVertical);
    names.alignment = NSLayoutAttributeLeading;
    names.spacing = 1;
    NSStackView *line = stack(@[check, icon, names], NSLayoutConstraintOrientationHorizontal);
    line.alignment = NSLayoutAttributeCenterY;
    line.spacing = 8;
    NSView *cell = [NSView new];
    fill(cell, line, 3);
    [names.widthAnchor constraintLessThanOrEqualToAnchor:cell.widthAnchor constant:-75].active = YES;
    return cell;
}

- (void)controlTextDidChange:(NSNotification *)notification { [self refresh]; }

- (void)selectApp:(NSButton *)sender {
    NSString *key = self.visible[sender.tag].identifier;
    if (sender.state) [self.selected addObject:key]; else [self.selected removeObject:key];
    [self updateCount];
}

- (void)choose:(id)sender {
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.allowsMultipleSelection = YES;
    panel.allowedContentTypes = @[UTTypeApplicationBundle];
    panel.directoryURL = [NSURL fileURLWithPath:@"/Applications"];
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
        if (result != NSModalResponseOK) return;
        for (NSURL *url in panel.URLs) {
            PDInstalledApp *item = applicationAtURL(url);
            if (!item) continue;
            self.catalog[item.identifier] = item;
            [self.selected addObject:item.identifier];
        }
        self.search.stringValue = @"";
        [self refresh];
    }];
}

- (void)change:(NSButton *)sender {
    if (!pd_change((int)sender.tag, NULL)) [self sync];
}
- (void)changeLanguage:(NSPopUpButton *)sender {
    if (!pd_change(5 + (int)sender.indexOfSelectedItem, NULL)) [self sync];
}
- (void)cancel:(id)sender { [self close]; }
- (void)save:(id)sender {
    NSArray *ordered = [self.selected.allObjects sortedArrayUsingSelector:@selector(compare:)];
    if (pd_change(4, (char *)[ordered componentsJoinedByString:@"\n"].UTF8String)) [self close];
}
- (void)windowWillClose:(NSNotification *)notification {
    if (settings == self) settings = nil;
}
@end

void pd_show_settings(void) {
    if (!settings) settings = [[PDSettings alloc] init];
    [NSApp activate];
    [settings showWindow:nil];
    [settings.window makeKeyAndOrderFront:nil];
}

void pd_sync_settings(int enabled, int links, int language) {
    automatic = enabled;
    cleanLinks = links;
    preferredLanguage = language;
    [settings sync];
}

static BOOL writePreview(NSWindow *window, NSString *directory, NSString *name) {
    NSView *view = window.contentView;
    [view layoutSubtreeIfNeeded];
    [view displayIfNeeded];
    NSBitmapImageRep *bitmap = [view bitmapImageRepForCachingDisplayInRect:view.bounds];
    if (!bitmap) return NO;
    [view cacheDisplayInRect:view.bounds toBitmapImageRep:bitmap];
    return [[bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}]
        writeToFile:[directory stringByAppendingPathComponent:name] atomically:YES];
}

static void verify(BOOL ok, const char *step) {
    if (ok) return;
    fprintf(stderr, "PlainDrop settings smoke failed: %s\n", step);
    exit(EXIT_FAILURE);
}

void pd_preview_settings(const char *directory) {
    NSString *output = [NSString stringWithUTF8String:directory];
    NSFileManager *files = NSFileManager.defaultManager;
    verify([NSImage imageNamed:@"PlainDropTray"] != nil, "packaged menu bar icon");
    verify([files createDirectoryAtPath:output withIntermediateDirectories:YES attributes:nil error:NULL], "output");
    NSString *fixtures = [output stringByAppendingPathComponent:[NSUUID.UUID.UUIDString stringByAppendingString:@".fixtures"]];
    NSArray *names = @[@"Paper Editor", @"Paper Editor", @"Reading Room"];
    for (NSUInteger index = 0; index < names.count; index++) {
        NSString *application = [fixtures stringByAppendingPathComponent:[NSString stringWithFormat:@"Fixture-%lu.app", index]];
        NSString *contents = [application stringByAppendingPathComponent:@"Contents"];
        verify([files createDirectoryAtPath:contents withIntermediateDirectories:YES attributes:nil error:NULL], "fixture bundle");
        NSDictionary *info = @{@"CFBundlePackageType": @"APPL", @"CFBundleDisplayName": names[index],
            @"CFBundleIdentifier": [NSString stringWithFormat:@"test.plaindrop.app-%lu", index],
            @"CFBundleIconFile": @"PlainDrop.icns"};
        verify([info writeToFile:[contents stringByAppendingPathComponent:@"Info.plist"] atomically:YES], "fixture plist");
        NSString *resources = [contents stringByAppendingPathComponent:@"Resources"];
        verify([files createDirectoryAtPath:resources withIntermediateDirectories:YES attributes:nil error:NULL], "fixture resources");
        NSString *icon = [NSBundle.mainBundle pathForResource:@"PlainDrop" ofType:@"icns"];
        NSString *target = [resources stringByAppendingPathComponent:@"PlainDrop.icns"];
        verify(icon && ([files fileExistsAtPath:target] || [files copyItemAtPath:icon toPath:target error:NULL]), "packaged icon");
    }
    verify(pd_change(4, "test.plaindrop.legacy") && pd_change(7, NULL), "initial settings");
    settings = [[PDSettings alloc] init];
    settings.fixture = YES;
    verify(writePreview(settings.window, output, @"macOS-general.png"), "general preview");
    NSArray *discovered = applications(@[fixtures]);
    verify(discovered.count == 3, "discover synthetic applications");
    for (PDInstalledApp *item in discovered) settings.catalog[item.identifier] = item;
    [settings showPage:1];
    settings.search.stringValue = @"paper";
    [settings refresh];
    verify(settings.visible.count == 2, "search includes both identically named apps");
    for (NSInteger row = 0; row < 2; row++) {
        NSButton *check = [NSButton new];
        check.tag = row;
        check.state = NSControlStateValueOn;
        [settings selectApp:check];
    }
    verify(settings.selected.count == 3, "multi-select preserves unavailable entry");
    [settings cancel:nil];
    char *cancelled = pd_exclusions();
    verify(strcmp(cancelled, "test.plaindrop.legacy") == 0, "cancel leaves exclusions intact");
    free(cancelled);

    settings = [[PDSettings alloc] init];
    settings.fixture = YES;
    for (PDInstalledApp *item in discovered) settings.catalog[item.identifier] = item;
    [settings.selected addObject:@"test.plaindrop.app-0"];
    [settings.selected addObject:@"test.plaindrop.app-1"];
    [settings showPage:1];
    verify(pd_change(6, NULL) && [settings.window.title isEqual:@"PlainDrop 设置"], "immediate language update");
    verify(writePreview(settings.window, output, @"macOS-excluded-apps.png"), "exclusions preview");
    [settings save:nil];
    char *saved = pd_exclusions();
    verify(strcmp(saved, "test.plaindrop.app-0\ntest.plaindrop.app-1\ntest.plaindrop.legacy") == 0, "save exclusions");
    free(saved);
    [files removeItemAtPath:fixtures error:NULL];
    puts("Private settings smoke passed");
    [NSApp terminate:nil];
}
