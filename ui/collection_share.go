package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type CollectionUser struct {
	ID       int64
	Username string
	Nickname string
}

func (u CollectionUser) label() string {
	if u.Nickname != "" && u.Username != "" && u.Username != u.Nickname {
		return u.Nickname + " · " + u.Username
	}
	if u.Nickname != "" {
		return u.Nickname
	}
	if u.Username != "" {
		return u.Username
	}
	return fmt.Sprintf("用户 %d", u.ID)
}

type collectionSharing interface {
	CollectionShareableUsers(context.Context, string) ([]CollectionUser, error)
	ShareCollection(context.Context, string, []int64, []int64) error
}

type recipientSearch struct{ keyword string }
type recipientList struct{ users []CollectionUser }
type recipientResult struct {
	query *recipientSearch
	list  *recipientList
}
type shareRequest struct {
	id                 string
	original, selected []int64
}
type shareResult struct {
	request *shareRequest
	success bool
}

type collectionShareForm struct {
	open     *ui.Signal[bool]
	keyword  *ui.Signal[string]
	query    *ui.Signal[*recipientSearch]
	selected *ui.Signal[*recipientList]
	save     *ui.Signal[*shareRequest]
	detail   *CollectionDetail
}

func newCollectionShareForm() *collectionShareForm {
	return &collectionShareForm{
		open: ui.NewSignal(false), keyword: ui.NewSignal(""),
		query: ui.NewSignal[*recipientSearch](nil), selected: ui.NewSignal(&recipientList{}),
		save: ui.NewSignal[*shareRequest](nil),
	}
}

func (f *collectionShareForm) reset() {
	f.save.Set(nil)
	f.open.Set(false)
	f.query.Set(nil)
	f.keyword.Set("")
	f.selected.Set(&recipientList{})
	f.detail = nil
}

func (f *collectionShareForm) search() {
	if f.open.Peek() && f.save.Peek() == nil {
		f.query.Set(&recipientSearch{keyword: strings.TrimSpace(f.keyword.Peek())})
	}
}

func (a *App) showCollectionShare() {
	detail := a.collectionDetail.Peek()
	f := a.collectionShare
	if detail == nil || !detail.CanShare || detail.Collection.ID != a.selectedCollectionID.Peek() || a.collectionsRequest.Peek().Shared || a.collectionDetailLoading.Peek() || !a.signedIn.Peek() || f.save.Peek() != nil {
		return
	}
	f.reset()
	f.detail = detail
	f.selected.Set(&recipientList{users: detail.SharedUsers})
	f.open.Set(true)
	f.search()
}

func (f *collectionShareForm) toggle(user CollectionUser) {
	if f.save.Peek() != nil {
		return
	}
	users := slices.Clone(f.selected.Peek().users)
	index := slices.IndexFunc(users, func(u CollectionUser) bool { return u.ID == user.ID })
	if index >= 0 {
		users = slices.Delete(users, index, index+1)
	} else {
		users = append(users, user)
	}
	f.selected.Set(&recipientList{users: users})
}

func recipientIDs(users []CollectionUser) []int64 {
	ids := make([]int64, len(users))
	for i, user := range users {
		ids[i] = user.ID
	}
	slices.Sort(ids)
	return ids
}

func (a *App) submitCollectionShare() {
	f := a.collectionShare
	if !f.open.Peek() || f.save.Peek() != nil || f.detail == nil || !a.signedIn.Peek() || f.detail != a.collectionDetail.Peek() || a.collectionsRequest.Peek().Shared {
		return
	}
	original := recipientIDs(f.detail.SharedUsers)
	selected := recipientIDs(f.selected.Peek().users)
	if slices.Equal(original, selected) {
		f.reset()
		return
	}
	f.save.Set(&shareRequest{id: f.detail.Collection.ID, original: original, selected: selected})
}

func (a *App) bindCollectionSharing() {
	provider, ok := a.service.(collectionSharing)
	if !ok {
		return
	}
	f := a.collectionShare
	matches := ui.NewAsync(f.query.Get, func(ctx context.Context, query *recipientSearch) (recipientResult, error) {
		if query == nil {
			return recipientResult{}, nil
		}
		users, err := provider.CollectionShareableUsers(ctx, query.keyword)
		if err != nil {
			return recipientResult{query: query}, nil
		}
		return recipientResult{query: query, list: &recipientList{users: users}}, nil
	})
	saved := ui.NewAsync(f.save.Get, func(ctx context.Context, req *shareRequest) (shareResult, error) {
		if req == nil {
			return shareResult{}, nil
		}
		err := provider.ShareCollection(ctx, req.id, req.original, req.selected)
		return shareResult{request: req, success: err == nil}, nil
	})
	ui.Watch(saved.Get, func(result, _ shareResult) {
		if result.request == nil || result.request != f.save.Peek() || !a.signedIn.Peek() {
			return
		}
		f.reset()
		a.refreshCollections()
		if !result.success {
			ui.Current().Toast("分享结果未确认，请刷新核对名单和权限。")
		} else if len(result.request.selected) == 0 {
			ui.Current().Toast("已取消分享")
		} else {
			ui.Current().Toast(fmt.Sprintf("已分享给 %d 人", len(result.request.selected)))
		}
	})
	ui.Watch(f.open.Get, func(open, _ bool) {
		if !open && f.save.Peek() != nil {
			f.open.Set(true)
		}
	})
	ui.Dialog(f.open, func(panel ui.Element) {
		panel.Style(s.Width(396), s.Gap(10))
		ui.Text("分享合集 · "+f.detail.Collection.Name).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.SingleLine(true))
		busy := func() bool { return f.save.Get() != nil }
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(f.keyword).Placeholder("昵称或账号").OnSubmit(f.search).Label("搜索分享用户").Style(s.Grow(1), s.Width(0))
			ui.Button("搜索").Disabled(busy).OnClick(f.search)
		})
		ui.Text(func() string {
			return fmt.Sprintf("已选 %d 人，移除全部并保存即可取消分享", len(f.selected.Get().users))
		}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(244)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Dynamic(func() {
					selected := f.selected.Get().users
					seen := make(map[int64]bool, len(selected))
					for _, user := range selected {
						seen[user.ID] = true
						f.recipientRow(user, "移除")
					}
					result := matches.Get()
					switch {
					case result.query != f.query.Get():
						ui.Text("正在读取用户…")
					case result.list == nil:
						ui.Text("读取失败，请重新搜索。")
					case len(result.list.users) == 0:
						ui.Text("没有匹配的用户")
					default:
						for _, user := range result.list.users {
							if !seen[user.ID] {
								f.recipientRow(user, "添加")
							}
						}
					}
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Spacer()
			ui.Button("取消").Disabled(busy).OnClick(f.reset)
			ui.Button("保存分享").Disabled(busy).OnClick(a.submitCollectionShare)
		})
	})
}

func (f *collectionShareForm) recipientRow(user CollectionUser, action string) {
	ui.ButtonBase().Label(action+user.label()).Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Gap(8), s.Radius(6), s.Hover(s.Background(shellCanvasHover))).Disabled(func() bool { return f.save.Get() != nil }).Children(func() {
		ui.Text(user.label()).Style(s.Grow(1), s.Width(0), s.SingleLine(true))
		ui.Text(action).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	}).OnClick(func() { f.toggle(user) })
}
