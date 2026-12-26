//go:build darwin && cgo

package tray

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

static const char* puffpinBundleVersion(void) {
	NSString *version = [[NSBundle mainBundle] objectForInfoDictionaryKey:@"CFBundleShortVersionString"];
	return version ? [version UTF8String] : NULL;
}
*/
import "C"

func platformVersion() string {
	cVersion := C.puffpinBundleVersion()
	if cVersion == nil {
		return ""
	}
	return C.GoString(cVersion)
}
