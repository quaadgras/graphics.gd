// The entry point of a Godot iOS app, for engines built by gd.
//
// Godot's own is written in Swift (platform/ios/app_ios.swift, with the scene
// of drivers/apple_embedded/godot_swiftui_view_controller.swift), which zig
// cannot compile: a SwiftUI App whose only scene hosts the engine's
// GDTViewController, with GDTAppDelegateIOS adapted as its delegate.
// This is that, in terms of UIKit: gd's stand-in for swift-frontend compiles
// this file in place of the Swift it is asked for.

#import <UIKit/UIKit.h>

@interface GDTViewController : UIViewController
@end

@interface GDTAppDelegateService : NSObject
+ (void)setViewController:(GDTViewController *)viewController;
@end

@interface GDTAppDelegate : NSObject <UIApplicationDelegate, UIWindowSceneDelegate>
@end

@interface GDTAppDelegateIOS : GDTAppDelegate
@end

// GDSceneDelegate is what a SwiftUI WindowGroup amounts to: a window with the
// engine's view controller at its root. Everything else about the scene is
// left to the engine's delegate, as it is when SwiftUI adapts it.
@interface GDSceneDelegate : GDTAppDelegateIOS
@property(strong, nonatomic) UIWindow *window;
@end

@implementation GDSceneDelegate

// Its own: UIWindowSceneDelegate declares window, so without this clang
// leaves it to the superclass, which (the engine's delegate) has none, and
// UIKit's setting it is an unrecognized selector.
@synthesize window = _window;

- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session options:(UISceneConnectionOptions *)connectionOptions {
	[super scene:scene willConnectToSession:session options:connectionOptions];
	if (![scene isKindOfClass:[UIWindowScene class]]) {
		return;
	}
	GDTViewController *viewController = [[GDTViewController alloc] init];
	[GDTAppDelegateService setViewController:viewController];
	self.window = [[UIWindow alloc] initWithWindowScene:(UIWindowScene *)scene];
	self.window.rootViewController = viewController;
	[self.window makeKeyAndVisible];
}

@end

@interface GDApplicationDelegate : GDTAppDelegateIOS
@end

@implementation GDApplicationDelegate

- (UISceneConfiguration *)application:(UIApplication *)application configurationForConnectingSceneSession:(UISceneSession *)connectingSceneSession options:(UISceneConnectionOptions *)options {
	UISceneConfiguration *configuration = [super application:application configurationForConnectingSceneSession:connectingSceneSession options:options];
	configuration.delegateClass = [GDSceneDelegate class];
	return configuration;
}

@end

int main(int argc, char *argv[]) {
	@autoreleasepool {
		return UIApplicationMain(argc, argv, nil, NSStringFromClass([GDApplicationDelegate class]));
	}
}
