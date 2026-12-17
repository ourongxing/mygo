# 游戏

游戏插件（`plugins/game`）提供游戏在普通应用功能之外所需的功能：MyGo 是应用框架，因此这些功能放在独立的包中，按需启用。全部用 Go 编写。原生 UI 绘制游戏的方式与其他内容相同：`game` 包在元素中运行游戏循环，并通过摄像机观察游戏世界，`game/gamepad` 包读取游戏手柄输入，核心包负责绘制像素画（[像素化位图](../ui/image.md)和[位图局部](../ui/drawing.md#图像和图标)）和播放声音（[`audio`](../audio.md)）。

[examples/mayoi](../../examples/mayoi) 是一个小型幸存者类游戏，以动画 MyGO!!!!! 为题材，MyGo 的名字正来源于此；它用到了上述全部功能，编译成 WebAssembly 后可以在这里游玩。点击游戏，然后用 WASD 或方向键移动：Tomori 会在怯场时独自唱歌、捡起石头，每次升级都可能有乐队成员加入，并在音乐中加入各自的声部。

<!-- app mayoi 480 -->

[examples/farm](../../examples/farm) 更平静，是一个可以耕种和浇水的农场。

## 游戏循环

`game.Game` 有两个方法：`Update` 根据玩家的输入把世界推进一步，`Draw` 把世界绘制出来。`game.View` 在元素中运行游戏：

```go
import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/game"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type farm struct {
	x, y   float32 // the player, in the world
	px, py float32 // where they were a step before
}

func (f *farm) Update(in *game.Input) {
	f.px, f.py = f.x, f.y
	if in.Down(ui.KeyD) {
		f.x += 2
	}
	if in.Pressed(ui.KeySpace) {
		f.jump()
	}
}

func (f *farm) Draw(p *ui.Painter, r ui.Rect, alpha float64) {
	// Between the last two steps, as far as the frame is into the next.
	x := f.px + (f.x-f.px)*float32(alpha)
	y := f.py + (f.y-f.py)*float32(alpha)
	p.ImageRegion(sheet, hero, ui.Rect{X: r.X + x, Y: r.Y + y, W: 48, H: 48}, ui.ImageOptions{})
}

mygo.NewWindow(mygo.WindowOptions{
	Title:   "Farm",
	Content: ui.View(func() { game.View(f).Style(s.Width(s.Fill), s.Height(s.Fill)) }),
})
```

游戏以固定时间步长更新，每秒 `game.Rate`（60）步，也可由游戏的 `Rate() int` 方法指定，与显示器刷新率无关，这与 Ebitengine 和 MonoGame 的做法相同：游戏在 60 Hz 和 120 Hz 的显示器上表现一致，物理模拟保持稳定。`Draw` 每帧运行；`alpha` 的范围是 0 到 1，表示当前帧在下一个时间步内的进度，用于在最近两次更新的位置之间插值绘制。暂停后（例如窗口不可见时），最多补算四分之一秒的更新。不限制帧率时（`MYGO_UNCAPPED=1`，见[帧节奏](../ui/rendering.md#帧节奏)），即使每秒绘制数千帧，更新步数仍不变，只是在步进之间更频繁地调用 `Draw`。

游戏可以实现 `FrameRate() float32` 单独指定绘制频率。返回 0 时跟随屏幕刷新，菜单可以请求每秒 30 帧。`Painter.AnimationFrameRate` 会向上取到能整除屏幕刷新率的帧率。`p.RefreshRate()` 返回屏幕的最高刷新率，未知时返回 0。Field 在高刷屏上对运动做插值，在 60 Hz 屏幕上直接显示最新状态。

### 输入

`game.Input` 提供当前更新步所读取的玩家输入：

| 方法 | 报告 |
|---|---|
| `Down(k)` | 键 `k` 被按住 |
| `Pressed(k)`, `Released(k)` | `k` 自上一步以来被按下或松开，即使发生在两步之间 |
| `Pointer()` | 指针相对于视图角落的位置，以及指针是否在视图上 |
| `PointerDown(b)`, `PointerPressed(b)`, `PointerReleased(b)` | 指针按钮 `b`（0 是主按钮） |
| `Wheel()` | 自上一步以来滚轮滚动的距离 |
| `Size()` | 视图的大小 |
| `Focused()` | 视图具有键盘焦点：失去焦点时游戏会暂停 |

按键按位置识别：无论哪种键盘布局，`KeyW` 都是 W 所在位置的键，WASD 正需要这样。视图出现时和被点击时获得键盘焦点，把带 ⌘、Ctrl 或 Alt 的按键留给菜单的快捷键，并在另一个元素获得键盘焦点时松开所有按住的键；窗口失去键盘焦点时，由平台松开按住的键。它用 `OnKey` 接收按下、用 `OnKeyUp` 接收松开，按 `KeyEvent.Physical` 识别。每一帧执行到期的时间步并绘制（`Painter.AnimationFrame`）：不运行任何绑定，也不进行布局。

### 测试

游戏的 `Update` 就是普通 Go 代码：不用窗口也能测试游戏世界。视图和其他元素一样在 `ui.Tester` 中运行：用 `KeyPress` 和 `KeyRelease` 让按键在帧之间保持按下；新帧到来时，若距上次更新已过一个时间步，就会执行一次更新。

## 摄像机

`game.Camera` 对准世界中的点 `X, Y`：该点显示在视图中央，放大 `Zoom` 倍，并旋转 `Rotation` 度，与 raylib 的 `Camera2D` 相同。`Draw` 通过它用世界自己的坐标绘制世界，并裁剪到视图：

```go
cam := game.Camera{X: player.x, Y: player.y, Zoom: 3}
cam.Draw(p, r, func() {
	for _, t := range tiles {
		p.ImageRegion(sheet, t.src, t.box) // culled where the camera does not look
	}
})
wx, wy := cam.ToWorld(r, px, py) // the pointer, in the world
```

不旋转时，世界按屏幕整像素移动，因此以整数单位绘制的图块边缘会与像素对齐；位图局部则按变换后的实际位置绘制，可以平滑移动。`Visible` 返回视图中可见的世界区域，供自行遍历图块的游戏使用；`Transform` 返回摄像机的变换，一个供 `Painter.Transform` 使用的 `ui.Matrix`。

整数缩放让 `Pixelated` 位图的每个像素占据相同整数个屏幕像素；其他缩放让像素保持方形，边缘在一个屏幕像素上混合。要在任意窗口大小下得到整数倍，请用 `IntegerFit` 适配像素缓冲区（见下文）。

## 像素级精确缩放

对于在任意窗口大小下都像素级精确的像素画，如 Godot 的视口拉伸和 Stardew Valley 绘制的那样，`game.IntegerFit` 返回 `r` 内居中的目标矩形，其大小是逻辑像素尺寸 `w×h` 能放下的最大整数倍 `k`（带黑边）：

```go
// world is a pixelated *ui.Bitmap of 480×270 pixels updated each frame.
func (f *farm) Draw(p *ui.Painter, r ui.Rect, alpha float64) {
	dst, _ := game.IntegerFit(p, 480, 270, r)
	p.Image(world, dst, ui.FillBox)
}
```

## 游戏手柄

`plugins/game/gamepad` 包读取游戏控制器，适用于原生 UI 应用和网页，覆盖 MyGo 运行的每个平台，包括浏览器。无论哪种手柄，都按同一种布局读取，即 W3C Gamepad API 和 SDL 游戏控制器数据库的标准布局：按位置排列的按钮、两个摇杆、模拟扳机和方向键。

```go
import "github.com/egoist/mygo/plugins/game/gamepad"

var last gamepad.State

func update() {
	pads := gamepad.Pads()
	if len(pads) == 0 {
		return
	}
	s := pads[0].State()
	x, y := s.LeftStick() // -1 to 1, right and down, with a dead zone
	player.move(x, y)
	if s.JustPressed(last, gamepad.South) {
		player.jump()
	}
	last = s
}
```

### 手柄

`Pads` 按连接顺序返回已连接的手柄，并且最多每秒查找一次新设备；游戏每帧调用一次。`Pad` 从连接时起存在，直到断开（`Connected` 变为 false，它离开 `Pads`）；重新插入后，它会是一个新的手柄。`Name` 是制造商对它的称呼。

`State` 以值的形式读取手柄当前各个控件的状态：保留上一个状态，就能区分刚刚按下（`JustPressed`）或松开（`JustReleased`）的按钮和一直按住的按钮。

### 布局

| 按钮 | Xbox | PlayStation | Nintendo |
|---|---|---|---|
| `South` | A | Cross | B |
| `East` | B | Circle | A |
| `West` | X | Square | Y |
| `North` | Y | Triangle | X |
| `LeftShoulder`, `RightShoulder` | LB, RB | L1, R1 | L, R |
| `LeftTrigger`, `RightTrigger` | LT, RT | L2, R2 | ZL, ZR |
| `Back`, `Start` | View, Menu | Create, Options | −, + |
| `LeftStickButton`, `RightStickButton` | LS, RS | L3, R3 | |
| `Up`, `Down`, `Left`, `Right` | d-pad | d-pad | d-pad |
| `Guide` | Xbox | PS | Home |

按钮的读数范围为 0 到 1（`Value`），扳机的值表示按压程度；达到四分之一时，`Pressed` 为真。轴（`Axis`）按手柄报告的值读取，范围为 -1 到 1，向右和向下为正；`LeftStick` 和 `RightStick` 应用径向死区（`Deadzone`，0.15），使摇杆静止时读数为零，并在各方向上都能达到最大值。

### 平台

| 平台 | 来源 | 手柄 |
|---|---|---|
| macOS | GameController.framework | Xbox、PlayStation、Switch Pro 和 MFi 控制器 |
| Windows | XInput | Xbox 控制器及兼容控制器（Steam Input 可将其他手柄映射为兼容设备）；Guide 通过 `XInputGetStateEx` |
| Linux | evdev，`/dev/input/event*` | 内核驱动报告为游戏手柄的设备，当前座席上的用户可读；Xbox 控制器的 X 和 Y 报告为 BTN_X 和 BTN_Y，按位置读取 |
| 浏览器 | Gamepad API | 具有标准映射的手柄；其他手柄按浏览器给出的顺序 |

在 macOS 上，手柄的输入只到达前台应用：应用在后台时读不到任何按下的键，正如游戏所期望。浏览器只有在页面看到手柄的某个按钮被按下后才会报告该手柄。没有 Steam Input 或让它变成 XInput 设备的驱动，Windows 看不到 PlayStation 或 Nintendo 控制器。

[examples/farm](../../examples/farm) 既可以用游戏手柄玩，也可以用键盘玩。

## 精灵堆叠

`plugins/game/spritestack` 用水平切片绘制像素画。`Scene` 保存物体和光源，`Camera` 把它们投影到画布或深度缓冲区。在[灯塔小岛示例](../../examples/stack)中，方向键控制旋转和俯仰，W 切换风动，N 切换夜景。

### 绘制到画布

把方形切片按从下到上的顺序横向排在 RGBA 图集中。这棵树有 16 张 16 × 16 像素的切片。模型只需创建一次，可以放到多个位置。`NewCanvas` 会创建空场景。也可以把已有场景赋给 `view.Scene`。

```go
tree := spritestack.Strip(atlas, image.Rect(0, 0, 256, 16))
view := spritestack.NewCanvas(atlas)
view.Objects = []spritestack.Object{{
	Model: tree, Pos: spritestack.V{20, 0}, Shadow: 6,
}}
canvas := ui.NewCanvas(384, 216)
canvas.Bitmap().Pixelated()
camera := spritestack.NewCamera(384, 216, 0.6)
```

在 `Draw` 中用弧度设置相机角度。世界坐标 `camera.Center` 投影到画面中心，再按 `camera.Shake` 指定的屏幕像素数偏移。

```go
camera.Angle = angle
view.PrepareView(camera)
canvas.Draw(p, view.Draw)
dst, _ := game.IntegerFit(p, 384, 216, r)
p.Image(canvas.Bitmap(), dst, ui.FillBox)
```

矩形切片用 `spritestack.Frames(atlas, rect, sliceWidth)` 读取。要合并多张素材，先用 `NewAtlas(width, height)` 创建图集，再逐张调用 `atlas.Add(sheet, sliceWidth)`。Add 返回模型和错误，长条素材可以跨行排列。全部添加完后把 `atlas.Image()` 传给 `NewCanvas`，之后保持图集像素不变。

### 投影与可见性

- `Object.Turn` 用弧度表示旋转角度，`Z` 是底部离地的层数，`Bend` 是顶端偏移的世界像素数。`Layers` 限制从底部开始显示的层数。设为 0 时显示全部切片。切换 `Model` 可以播放逐帧动画。
- `camera.SetTilt` 接收相对地平线的仰角，单位为弧度。它会设置 `Squash` 和 `Rise`。之后可以缩放 `Rise` 调整层间距。
- 在画布上按 1:1 绘制时，`PrepareView` 会跳过画面外和被完全遮挡的切片。如果需要对绘制结果应用坐标变换，用 `Prepare` 保留完整几何数据。两者都按高度从低到高绘制，同高度时靠后的物体覆盖靠前的物体。
- 用 `Camera.Project(x, y, z)` 定位标签，用 `Camera.Unproject(u, v, z)` 把画布坐标还原到指定高度的世界平面。给玩家前方的遮挡物设置 `Occluder`，把 `Canvas.Reveal` 设为包围玩家的画布矩形，就会打开一个边缘带抖动效果的椭圆窗口。设为空矩形即可关闭。

### 光照

每个视图使用一个 `Lighting`。把光源添加到场景里。两种渲染器都选择离相机最近的 16 个有效光源。

```go
lighting := spritestack.Lighting{Ambient: [3]float32{.3, .35, .55}}
view.Lights = []spritestack.Light{{
	Pos: spritestack.V{20, 10}, Radius: 70, Strength: 1,
	Color: [3]float32{1, .8, .5},
}}
```

准备好视图后，把 `canvas.Draw(p, view.Draw)` 换成 `lighting.Draw(p, canvas, view, nil)`。最后一个参数可以传入 `func(*ui.Painter)` 来绘制背景。相邻像素的高度差用于边缘明暗和接触阴影。

`NewCanvas` 支持半透明素材。`NewIndexedCanvas` 返回视图和错误，要求像素只有完全透明和完全不透明两种状态，且不透明颜色不超过 65,536 种。它能在同一次绘制中写入物体颜色索引和高度。自定义着色器时，`DrawHeights` 将可见层号写入红色通道，范围为 1 到 255，地面为 0。`DrawIndexed` 把调色板坐标写入红、绿通道，高度写入蓝色通道。合成前先单独绘制背景和 `DrawBase`。

### 使用深度缓冲绘制

需要深度测试、分部动画、方向精灵、风和天气时，使用 `NewRenderer`。两条路径都支持切片的位置、旋转、高度、层数范围、弯曲和地面阴影。`Scale`、`Paint`、`Phase`、`Sway` 和 `Flash` 仅在深度渲染时生效。`Occluder` 用于画布的遮挡开窗效果。

下面的函数用同一份图集、`view.Scene` 和相机绘制一帧。堆叠素材的透明度必须是 0 或 255，其他值留给材质标记。

```go
func picture(atlas *image.RGBA, scene *spritestack.Scene, camera spritestack.Camera) (*image.RGBA, error) {
	art, err := spritestack.NewAssets(atlas)
	if err != nil {
		return nil, err
	}
	r, err := spritestack.NewRenderer(art)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	r.Prepare(scene, camera, spritestack.Options{})
	if err := r.Draw(nil); err != nil {
		return nil, err
	}
	return r.Read(nil)
}
```

游戏运行时复用渲染器，退出时关闭。在 `Prepare` 之后调用 `renderer.DrawForView(overlay)`，检查错误，再用 `p.Image(renderer.Picture(), dst, ui.FillBox)` 显示画面。覆盖层不受光照影响。在 macOS 上，MyGo 共享 Metal 纹理和命令队列。其他桌面系统使用软件渲染。`NewSoftwareRenderer` 也能在无 GPU 的环境下运行。

使用导出的素材时，把以素材目录为根的 `fs.FS` 传给 `spritestack.Load(files)`。确认模型存在后，用 `spritestack.Place(art.Model(id), pos)` 放置模型。每个固定步调用一次 `scene.Update(dt)`。把 `scene.Day` 设在 [0, 1) 范围内即可启用昼夜变化和入夜后亮起的光源。默认负值保留原色。

要在两次更新之间插帧，用 `spritestack.Motion` 保存上一步的位置，每次更新前调用 `previous.Capture(scene)`。绘制时给 `Prepare` 传入 `spritestack.Options{Previous: &previous, Alpha: float32(alpha)}`。更新前后保持移动物体、精灵和推开草木的角色索引稳定。传送时跳过一步 `Previous`。相机也按相同比例插值，再用 `camera.SnapScreen()` 对齐屏幕像素。

建立索引前给移动角色设置 `Moving`。把静态物体放在移动物体前面，启用 `Options.CacheStill`，相机平移时就能复用静态几何数据。风和踩踏效果仍然逐帧更新。修改静态物体后调用 `scene.Regrid()`。碰撞范围变化时还要重新调用 `scene.Collision(walls)`。

## 静态地图与碰撞

`plugins/game/spatial` 可以独立于渲染器使用。在初始化时向 `Space` 添加圆形和矩形障碍物，每次 `Update` 移动圆形角色。矩形参数为半宽、半高和顺时针旋转的弧度。`MoveCircle` 检测整段移动路径，碰到障碍时沿边缘滑动。

```go
var world spatial.Space
world.AddCircle(60, 15, 8)
world.AddBox(0, 30, 80, 2, math.Pi/6)
x, y := world.MoveCircle(10, 10, 5, dx, dy)
```

`MoveCircleIf` 可以按插入顺序生成的 ID 筛选障碍物，除了位置还返回最后一次接触的法线。需要处理高度时，把 `spatial.Wall` 加到 `spatial.Collision`，也可以用 `scene.Collision(walls)` 创建索引。它的 `Move` 和 `FirstWall` 接收左闭右开的高度区间。扇形命中检测用 `spatial.Arc`，小规模人群中的圆形角色分离用 `spatial.Separate`。

大型地图可以把每个静态物体的占地范围加入 `spatial.Grid`，范围要包含风吹时的最大偏移。零值网格的单元边长为 128。把场景最高层数传给 `camera.Bounds(top)`，用它返回的矩形查询地图。`Grid.Query` 按插入顺序返回匹配的 ID，结果在下次查询前有效。移动中的角色可以单独管理。

[关卡查看器](../../examples/levelview) 用这两个包读取本机的 Susuki 文件。运行 `go run ./examples/levelview -walk -night`，可以观察相机跟随、草丛互动、碰撞和随身灯光。

## 粒子与音频

`plugins/game/particles` 可以在没有窗口时运行粒子爆发和持续发射器。发射前要设置 `System[T].Limit`。每个粒子借用一个指向 `T` 类型显示数据的指针。指定相同的非零 `Seed` 和固定步长可以复现同一次运行。堆叠场景在 `scene.Update(dt)` 中推进 `scene.Effects`。

`plugins/game/audio` 混合单声道音效和循环音乐。用 `audio.NewMixer()` 创建混音器，通过 `Play` 添加音效，用 `SetMusic` 传入解码器。音效和解码器由调用方管理。`Mix` 填充 44.1 kHz 的双声道交错缓冲区。`MixInto` 把同样的音频流混入缓冲区已有的音频。60 Hz 下每次更新对应 735 对左右声道采样。

## 可玩的 Field 关卡

把 Susuki 和 MyGo 放在同一目录，在 MyGo 根目录运行以下命令。可以用 `--root` 指定其他 Susuki 目录。

```sh
go run ./examples/field
go run ./examples/field --bench
go run ./examples/field --bench --scene fight-test
```

第一条命令启动 [Field](../../examples/field)。沿路前往神社。用 WASD 移动，J 或鼠标左键攻击，F 或右键格挡，Shift 或空格冲刺，Q 旋斩，E 放出剑气。命中可以恢复气力。按 Esc 可以暂停、调整选项或重新开始。后两条命令分别在离屏环境中测试完整路线和战斗。

Field 每秒更新 60 次，每次计算两个战斗步。游玩时窗口默认跟随屏幕刷新率。在 160 Hz 屏幕上可加 `--fps 80` 降低绘制开销。像 Shift 冲刺这样的独立修饰键操作，可以在 `Update` 中检查 `in.PressedModifiers() & ui.Shift != 0`。安装 ffmpeg 后运行以下命令，可按精确的 120 帧录制 8 秒插值视频。

```sh
go run ./examples/field --hidden --script --size 1600x900 --scale 2 \
  --fps 120 --frames 480 --video ../susuki/out/play-120.mp4
```

[关卡数据](../../examples/field/level.go)、菜单、粒子预设、环境音和战斗规则都在示例中。[地形](../../examples/field/meadow.go)通过 `GroundShader` 提供 Go 像素函数和 [Metal 函数](../../examples/field/meadow.metal)。创建渲染器前设置 `Assets.Ground`。各个场景通过 `Scene.Ground` 传入 3 个四维浮点向量。留空时使用 `Assets.Background` 指定的背景色。
