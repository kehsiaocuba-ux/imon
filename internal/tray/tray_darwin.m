//go:build darwin && cgo

// The menu bar icon of imon (see tray_darwin.go). Every Cocoa call runs on
// the main thread; the functions called from Go hand their work to it.

#import <Cocoa/Cocoa.h>
#include "_cgo_export.h"

@interface ImonTray : NSObject
@property (strong) NSStatusItem *item;
@property (strong) NSMenu *menu;
@property (strong) NSImage *image;
@property (strong) NSMutableDictionary<NSNumber *, NSMenuItem *> *items;
- (void)clicked:(id)sender;
@end

@implementation ImonTray
- (void)clicked:(id)sender {
	imonTrayClicked((int)[(NSMenuItem *)sender tag]);
}
@end

static ImonTray *tray;

static NSImage *imageFrom(const void *png, int len) {
	NSData *data = [NSData dataWithBytes:png length:(NSUInteger)len];
	NSImage *img = [[NSImage alloc] initWithData:data];
	[img setSize:NSMakeSize(18, 18)]; // points: a 36 px image is sharp on Retina screens
	return img;
}

void imonTrayInit(const void *png, int len) {
	[NSApplication sharedApplication];
	// no Dock icon and no menu of its own: imon lives in the menu bar
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	tray = [[ImonTray alloc] init];
	tray.menu = [[NSMenu alloc] init];
	[tray.menu setAutoenablesItems:NO];
	tray.items = [NSMutableDictionary dictionary];
	tray.image = imageFrom(png, len);
}

void imonTrayAddItem(int ident, const char *title, int kind, int checked) {
	if (kind == 1) {
		[tray.menu addItem:[NSMenuItem separatorItem]];
		return;
	}
	NSString *t = [NSString stringWithUTF8String:title];
	NSMenuItem *mi = [[NSMenuItem alloc] initWithTitle:t action:@selector(clicked:) keyEquivalent:@""];
	[mi setTarget:tray];
	[mi setTag:ident];
	if (kind == 2) {
		[mi setState:(checked ? NSControlStateValueOn : NSControlStateValueOff)];
	}
	if (kind == 3) {
		[mi setEnabled:NO];
		[mi setAction:NULL];
	}
	[tray.menu addItem:mi];
	tray.items[@(ident)] = mi;
}

void imonTrayRun(void) {
	tray.item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
	[tray.item.button setImage:tray.image];
	[tray.item.button setToolTip:@"imon"];
	[tray.item setMenu:tray.menu];
	[NSApp run];
}

void imonTraySetStatus(const char *label, const char *tooltip, const void *png, int len) {
	NSString *l = [NSString stringWithUTF8String:label];
	NSString *t = [NSString stringWithUTF8String:tooltip];
	NSImage *img = png != NULL && len > 0 ? imageFrom(png, len) : nil;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSMenuItem *first = [tray.menu numberOfItems] > 0 ? [tray.menu itemAtIndex:0] : nil;
		if (first != nil && ![first isEnabled]) {
			[first setTitle:l];
		}
		[tray.item.button setToolTip:t];
		if (img != nil) {
			tray.image = img;
			[tray.item.button setImage:img];
		}
	});
}

void imonTraySetChecked(int ident, int checked) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSMenuItem *mi = tray.items[@(ident)];
		[mi setState:(checked ? NSControlStateValueOn : NSControlStateValueOff)];
	});
}

void imonTrayQuit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp stop:nil];
		// stop takes effect after the next event: send one
		NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint
			modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
		[NSApp postEvent:e atStart:YES];
	});
}
