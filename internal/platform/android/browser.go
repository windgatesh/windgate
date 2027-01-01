//go:build android

package android

import (
	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

const browserClass = "com/windgatesh/windgate/Browser"

func OpenLink(link string) error {
	return call(func(env jni.Env) error {
		cls, err := class(env, browserClass)

		if err != nil {
			return err
		}

		mid := jni.GetStaticMethodID(env, cls, "open", "(Landroid/content/Context;Ljava/lang/String;)V")
		return jni.CallStaticVoidMethod(env, cls, mid, jni.Value(app.AppContext()), jni.Value(jni.JavaString(env, link)))
	})
}

func DeviceName() string {
	name := ""

	call(func(env jni.Env) error {
		cls, err := class(env, browserClass)

		if err != nil {
			return err
		}

		mid := jni.GetStaticMethodID(env, cls, "device", "(Landroid/content/Context;)Ljava/lang/String;")
		found, err := jni.CallStaticObjectMethod(env, cls, mid, jni.Value(app.AppContext()))

		if err != nil {
			return err
		}

		name = jni.GoString(env, jni.String(found))
		return nil
	})

	return name
}
