package com.sanguo.slg;

import android.app.Activity;
import android.graphics.Insets;
import android.graphics.Rect;
import android.os.Build;
import android.view.DisplayCutout;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowMetrics;

public final class LoginWindowInsets {
    private LoginWindowInsets() {}

    // 返回 Surface 宽高和其中可安全放置控件的矩形，坐标以 Surface 左上角为原点。
    public static int[] read(Activity activity, View surface) {
        if (surface == null || !surface.isAttachedToWindow()
                || surface.getWidth() <= 0 || surface.getHeight() <= 0) {
            return null;
        }

        Rect safeBounds = readStableWindowBounds(activity, surface);
        if (safeBounds == null) {
            return null;
        }

        int[] location = new int[2];
        surface.getLocationOnScreen(location);
        int width = surface.getWidth();
        int height = surface.getHeight();
        // Surface 可能已经被窗口缩进。先在屏幕坐标求交再转为局部坐标。
        if (!safeBounds.intersect(location[0], location[1], location[0] + width, location[1] + height)) {
            return null;
        }
        safeBounds.offset(-location[0], -location[1]);
        return new int[] { width, height, safeBounds.left, safeBounds.top, safeBounds.right, safeBounds.bottom };
    }

    @SuppressWarnings("deprecation")
    private static Rect readStableWindowBounds(Activity activity, View surface) {
        if (Build.VERSION.SDK_INT >= 30) {
            WindowMetrics metrics = activity.getWindowManager().getCurrentWindowMetrics();
            // 短暂显示系统栏时，它们会覆盖同一片区域且不会改变 Unity Surface 尺寸。
            Insets insets = metrics.getWindowInsets().getInsetsIgnoringVisibility(
                    WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout());
            Rect bounds = metrics.getBounds();
            return new Rect(bounds.left + insets.left, bounds.top + insets.top,
                    bounds.right - insets.right, bounds.bottom - insets.bottom);
        }

        WindowInsets insets = surface.getRootWindowInsets();
        if (insets == null) {
            return null;
        }
        int left = insets.getStableInsetLeft();
        int top = insets.getStableInsetTop();
        int right = insets.getStableInsetRight();
        int bottom = insets.getStableInsetBottom();
        if (Build.VERSION.SDK_INT >= 28) {
            DisplayCutout cutout = insets.getDisplayCutout();
            if (cutout != null) {
                left = Math.max(left, cutout.getSafeInsetLeft());
                top = Math.max(top, cutout.getSafeInsetTop());
                right = Math.max(right, cutout.getSafeInsetRight());
                bottom = Math.max(bottom, cutout.getSafeInsetBottom());
            }
        }

        View decor = activity.getWindow().getDecorView();
        int[] location = new int[2];
        decor.getLocationOnScreen(location);
        return new Rect(location[0] + left, location[1] + top,
                location[0] + decor.getWidth() - right, location[1] + decor.getHeight() - bottom);
    }
}
