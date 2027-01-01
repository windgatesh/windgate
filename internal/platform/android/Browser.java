package com.windgatesh.windgate;

import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.provider.Settings;

public final class Browser {
	public static void open(Context context, String link) {
		context.startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(link)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));
	}

	public static String device(Context context) {
		String name = Settings.Global.getString(context.getContentResolver(), Settings.Global.DEVICE_NAME);
		return name == null || name.isEmpty() ? android.os.Build.MODEL : name;
	}
}
