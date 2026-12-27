package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type collectionCreator interface {
	CreateCollection(context.Context, string, []string) (Collection, error)
}

type collectionCreateRequest struct {
	name string
	ids  []string
}

type collectionCreateResult struct {
	request    *collectionCreateRequest
	collection Collection
	message    string
}

type collectionCreateForm struct {
	open          *ui.Signal[bool]
	name, message *ui.Signal[string]
	ids           []string
	request       *ui.Signal[*collectionCreateRequest]
}

func newCollectionCreateForm() *collectionCreateForm {
	return &collectionCreateForm{open: ui.NewSignal(false), name: ui.NewSignal(""), message: ui.NewSignal(""), request: ui.NewSignal[*collectionCreateRequest](nil)}
}

func (f *collectionCreateForm) reset() {
	f.request.Set(nil)
	f.open.Set(false)
	f.name.Set("")
	f.message.Set("")
	f.ids = nil
}

func (a *App) showCollectionForm() {
	f := a.collectionForm
	if f.request.Peek() == nil {
		f.reset()
		f.ids = a.selectedResourceIDs()
	}
	if len(f.ids) > 0 {
		f.open.Set(true)
	}
}

func (a *App) submitCollection() {
	f := a.collectionForm
	if !a.signedIn.Peek() || !f.open.Peek() || f.request.Peek() != nil || len(f.ids) == 0 {
		return
	}
	name := strings.TrimSpace(f.name.Peek())
	if name == "" || utf8.RuneCountInString(name) > 120 {
		f.message.Set("请输入 1 至 120 个字符的合集名称。")
		return
	}
	f.message.Set("正在创建合集…")
	f.request.Set(&collectionCreateRequest{name: name, ids: f.ids})
}

func (a *App) createCollection(ctx context.Context, req *collectionCreateRequest) (collectionCreateResult, error) {
	creator, ok := a.service.(collectionCreator)
	if req == nil || !ok {
		return collectionCreateResult{request: req, message: "当前客户端暂不支持创建合集。"}, nil
	}
	collection, err := creator.CreateCollection(ctx, req.name, req.ids)
	result := collectionCreateResult{request: req, collection: collection}
	if err != nil || collection.ID == "" {
		result.message = "未能确认创建结果，请先在我的合集中核对。"
		var coded publicCodeError
		if errors.As(err, &coded) {
			switch coded.PublicCode() {
			case "forbidden":
				result.message = "当前账号无权将所选素材加入合集。"
			case "unauthorized":
				result.message = "登录已过期，请重新登录。"
			case "invalid_request":
				result.message = "请检查合集名称和所选素材是否有效。"
			}
		}
	}
	return result, nil
}

func (a *App) bindCollectionCreation() {
	f := a.collectionForm
	creation := ui.NewAsync(f.request.Get, a.createCollection)
	ui.Watch(creation.Get, func(result, _ collectionCreateResult) {
		if result.request == nil || result.request != f.request.Peek() || !a.signedIn.Peek() {
			return
		}
		f.request.Set(nil)
		if result.message != "" {
			f.message.Set(result.message)
			f.open.Set(true)
			return
		}
		a.clearMaterialSelection()
		a.closeMaterialPreview()
		a.resetCollectionsState()
		a.selectedCollectionID.Set(result.collection.ID)
		a.openCollectionsPage()
		ui.Current().Toast(fmt.Sprintf("已创建合集，收录 %d / %d 项素材", result.collection.ItemCount, len(result.request.ids)))
	})
	ui.Watch(f.open.Get, func(open, _ bool) {
		if !open && f.request.Peek() != nil {
			f.open.Set(true)
		}
	})
	ui.Dialog(f.open, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Gap(12))
		ui.Text(fmt.Sprintf("新建合集 · %d 项素材", len(f.ids))).Style(s.FontWeight(s.Semibold), s.FontSize(16))
		ui.TextInput(f.name).Placeholder("合集名称").OnSubmit(a.submitCollection).Label("合集名称").Style(s.Width(s.Fill))
		ui.Text(f.message).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool { return f.message.Get() == "" })
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Spacer()
			ui.Button("取消").Disabled(func() bool { return f.request.Get() != nil }).OnClick(func() { f.open.Set(false) })
			ui.Button("创建合集").Disabled(func() bool { return f.request.Get() != nil }).OnClick(a.submitCollection)
		})
	})
}
