package plantuml

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

// 生成一张整体填充指定颜色的 PNG，再解码回来，模拟 PlantUML 渲染出的图
func uniformImage(t *testing.T, c color.Color) image.Image {
	t.Helper()
	src := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			src.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatalf("编码 PNG 失败: %v", err)
	}
	img, _, err := image.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("解码 PNG 失败: %v", err)
	}
	return img
}

func nrgba(c color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(c).(color.NRGBA)
}

// 护眼草绿背景（skinparam backgroundColor #C7EDCC）要原样取出来
func TestBackgroundColorOf_FollowsImage(t *testing.T) {
	want := color.NRGBA{R: 0xC7, G: 0xED, B: 0xCC, A: 0xFF}
	got := nrgba(backgroundColorOf(uniformImage(t, want)))
	if got != want {
		t.Errorf("背景色 = %v, 期望 %v", got, want)
	}
}

// 透明背景的图不铺色
func TestBackgroundColorOf_TransparentStaysTransparent(t *testing.T) {
	got := nrgba(backgroundColorOf(uniformImage(t, color.NRGBA{A: 0})))
	if got.A != 0 {
		t.Errorf("透明图的背景色 alpha = %d, 期望 0", got.A)
	}
}

// 没有图 / 空图时返回透明，不能 panic
func TestBackgroundColorOf_NilOrEmpty(t *testing.T) {
	if got := nrgba(backgroundColorOf(nil)); got.A != 0 {
		t.Errorf("nil 图的背景色 = %v, 期望透明", got)
	}
	if got := nrgba(backgroundColorOf(image.NewNRGBA(image.Rect(0, 0, 0, 0)))); got.A != 0 {
		t.Errorf("空图的背景色 = %v, 期望透明", got)
	}
}

// 端到端：真的用本机 PlantUML 渲染一张草绿背景的图，装进 Fyne 的测试窗口（软件渲染、不需要显示器），
// 窗口远大于图时，图以外的四角也必须是草绿色，不能是主题的白底。本机没有 PlantUML 时跳过。
func TestViewerBackgroundFillsWindow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "green.puml")
	src := "@startuml\nskinparam backgroundColor #C7EDCC\n[a] --> [b]\n@enduml\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	a := test.NewApp()
	defer a.Quit()
	v, err := NewViewer(path)
	if err != nil {
		t.Fatal(err)
	}
	defer v.StopMonitoring()
	if !v.rendered {
		t.Skip("本机没有可用的 PlantUML（jar 或命令行），跳过端到端渲染")
	}

	w := test.NewWindow(v.GetCanvas())
	defer w.Close()
	w.Resize(fyne.NewSize(900, 700))
	got := w.Canvas().Capture()
	want := color.NRGBA{R: 0xC7, G: 0xED, B: 0xCC, A: 0xFF}
	// 往里缩 20px 避开窗口自身 4px 的内边距（那一圈是窗口底色，不归查看器管）
	b := got.Bounds().Inset(20)
	for _, p := range []image.Point{
		{b.Min.X, b.Min.Y}, {b.Max.X, b.Min.Y}, {b.Min.X, b.Max.Y}, {b.Max.X, b.Max.Y},
		{(b.Min.X + b.Max.X) / 2, b.Min.Y}, {(b.Min.X + b.Max.X) / 2, b.Max.Y},
	} {
		if c := nrgba(got.At(p.X, p.Y)); c != want {
			t.Errorf("窗口 %v 处颜色 = %v, 期望图的背景色 %v（图以外露出了别的底色）", p, c, want)
		}
	}
}
