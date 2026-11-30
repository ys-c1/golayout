package model

// Layer 是元素在所属容器内的相对序号：容器内第 i 个元素应为 i，0 为最底。
// 序号只在容器内比较、不跨容器；容器重建后必须重新导出。
type Layer int

// Element 是容器内的一个元素。
//   - Reused 表示容器重建时它被复用（而不是新建）。
//   - Derived 表示 Layer 来自一次导出（创建时的导出或 Derive*），不是重建留下的值。
type Element struct {
	ID      int
	Layer   Layer
	Reused  bool
	Derived bool
}

// Container 是按目标顺序排列的元素。
type Container struct {
	Elements      []*Element
	Rebuilds      int // 可见重建次数
	Derives       int // 导出层序的次数
	ZeroingEvents int // 被重建/复用归零的 (元素, 轮次) 累计次数
}

// NewContainer 建容器：元素按位置拥有正确序号，视为创建时已导出。
// reusedIDs 里的元素会在下一次可见重建时被复用。
func NewContainer(n int, reusedIDs []int) *Container {
	reused := make(map[int]bool, len(reusedIDs))
	for _, id := range reusedIDs {
		reused[id] = true
	}
	c := &Container{Elements: make([]*Element, n)}
	for i := range c.Elements {
		c.Elements[i] = &Element{ID: i, Layer: Layer(i), Reused: reused[i], Derived: true}
	}
	return c
}

// Required 返回第 i 个元素应得的相对序号。
func Required(i int) Layer { return Layer(i) }

// Rebuild 是可见重建：被复用的元素由重建重新挂载，序号归零且未经导出；
// 新建（未复用）的元素在重建中创建，序号随创建导出。
func (c *Container) Rebuild() {
	for i, e := range c.Elements {
		if e.Reused {
			e.Layer = 0
			e.Derived = false
			c.ZeroingEvents++
			continue
		}
		e.Layer = Layer(i)
		e.Derived = true
	}
	c.Rebuilds++
}

// Reattach 是只复用不重建：被复用的元素挂回框架，但框架既不做可见重建，
// 也不导出层序，序号停在 0。未复用的元素保持原状。
func (c *Container) Reattach() {
	for _, e := range c.Elements {
		if e.Reused {
			e.Layer = 0
			e.Derived = false
			c.ZeroingEvents++
		}
	}
}

// DeriveAll 重新导出全部元素的相对序号。
func (c *Container) DeriveAll() {
	for i, e := range c.Elements {
		e.Layer = Layer(i)
		e.Derived = true
	}
	c.Derives++
}

// DeriveReused 只给被复用的元素重新导出层序；未复用的元素在重建时已导出。
func (c *Container) DeriveReused() {
	for i, e := range c.Elements {
		if e.Reused {
			e.Layer = Layer(i)
			e.Derived = true
		}
	}
	c.Derives++
}

// ReusedIDs 返回被复用的元素编号。
func (c *Container) ReusedIDs() []int {
	out := make([]int, 0, len(c.Elements))
	for _, e := range c.Elements {
		if e.Reused {
			out = append(out, e.ID)
		}
	}
	return out
}

// MustRebuild 返回层序必须重建的元素编号：序号未经导出的那些。
// 新建元素在重建中已完成导出，所以这里只会剩下被复用的元素。
func (c *Container) MustRebuild() []int {
	out := make([]int, 0, len(c.Elements))
	for _, e := range c.Elements {
		if !e.Derived {
			out = append(out, e.ID)
		}
	}
	return out
}

// Wrong 返回层号不等于应有相对序号的元素编号。
func (c *Container) Wrong() []int {
	out := make([]int, 0, len(c.Elements))
	for i, e := range c.Elements {
		if e.Layer != Required(i) {
			out = append(out, e.ID)
		}
	}
	return out
}

// Layers 返回当前的层号序列，便于逐位比较。
func (c *Container) Layers() []Layer {
	out := make([]Layer, len(c.Elements))
	for i, e := range c.Elements {
		out[i] = e.Layer
	}
	return out
}
