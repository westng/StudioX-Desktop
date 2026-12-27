package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pickedVideoFile struct {
	LocalPath    string
	FileName     string
	RelativePath string
	SizeBytes    int64
}

type pickedVideoFilesSnapshot struct {
	Files []pickedVideoFile
}

type videoUploadPickOutcome struct {
	Sequence uint64
	Files    *pickedVideoFilesSnapshot
	Error    string
}

func (a *App) setUIPost(post func(func())) {
	a.uiPostMu.Lock()
	a.uiPost = post
	a.uiPostMu.Unlock()
}

func (a *App) postUI(fn func()) {
	a.uiPostMu.RLock()
	post := a.uiPost
	a.uiPostMu.RUnlock()
	if post != nil {
		post(fn)
		return
	}
	fn()
}

func (a *App) resetVideoUploadState() {
	a.cancelVideoUploadBatch()
	a.videoUploadPublishSeq.Set(0)
	a.videoUploadPickerReq.Set(0)
	a.videoUploadWorkspaceReq.Set(0)
	a.videoUploadCreateReq.Set(videoUploadCreateDirRequest{})
	a.videoUploadWorkspace.Set(nil)
	a.videoUploadLoading.Set(false)
	a.videoUploadError.Set("")
	a.videoUploadNotice.Set("")
	a.videoUploadDirID.Set(0)
	a.videoUploadDirMenuOpen.Set(false)
	a.videoUploadCreateOpen.Set(false)
	a.videoUploadCreateName.Set("")
	a.videoUploadCreateBusy.Set(false)
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{})
	a.videoUploadSelectedIDs.Set("")
	a.videoUploadActiveID.Set("")
	a.videoUploadTagSearch.Set("")
	a.videoUploadBusy.Set(false)
	a.videoUploadPickerBusy.Set(false)
}

func (a *App) refreshVideoUploadWorkspace() {
	if !a.ServiceAvailable() || !a.signedIn.Peek() {
		return
	}
	a.sequence++
	a.videoUploadLoading.Set(true)
	a.videoUploadError.Set("")
	a.videoUploadWorkspaceReq.Set(a.sequence)
}

func (a *App) fetchVideoUploadWorkspace(ctx context.Context, sequence uint64) (videoUploadWorkspaceOutcome, error) {
	if sequence == 0 {
		return videoUploadWorkspaceOutcome{}, nil
	}
	uploader, ok := a.service.(videoUploader)
	if !ok {
		return videoUploadWorkspaceOutcome{Sequence: sequence, Error: "当前客户端未启用成片上传服务。"}, nil
	}
	data, err := uploader.LoadVideoUploadWorkspace(ctx)
	if err != nil {
		return videoUploadWorkspaceOutcome{
			Sequence: sequence,
			Error:    videoUploadWorkspaceFailureMessage(err),
		}, nil
	}
	return videoUploadWorkspaceOutcome{
		Sequence: sequence,
		Data: &videoUploadWorkspaceSnapshot{
			Directories:        data.Directories,
			DefaultDirectoryID: data.DefaultDirectoryID,
			TagGroups:          data.TagGroups,
		},
	}, nil
}

func videoUploadWorkspaceFailureMessage(err error) string {
	var codedError publicCodeError
	if errors.As(err, &codedError) {
		switch codedError.PublicCode() {
		case "unauthorized":
			return "登录状态已失效，请重新登录后再查看上传成片。"
		case "forbidden":
			return "当前账号缺少上传成片目录或成片标签权限。"
		case "transport", "timeout":
			return "无法连接云端服务，请检查网络后重试。"
		}
	}
	return "读取成片目录和标签失败，请稍后重试。"
}

func (a *App) currentVideoUploadDirectory() *VideoUploadDirectory {
	snap := a.videoUploadWorkspace.Get()
	if snap == nil {
		return nil
	}
	targetID := a.videoUploadDirID.Get()
	for idx := range snap.Directories {
		if snap.Directories[idx].ID == targetID {
			dir := snap.Directories[idx]
			return &dir
		}
	}
	return nil
}

func (a *App) currentVideoUploadDirectoryPeek() *VideoUploadDirectory {
	snap := a.videoUploadWorkspace.Peek()
	if snap == nil {
		return nil
	}
	targetID := a.videoUploadDirID.Peek()
	for idx := range snap.Directories {
		if snap.Directories[idx].ID == targetID {
			dir := snap.Directories[idx]
			return &dir
		}
	}
	return nil
}

func (a *App) submitCreateVideoUploadDir() {
	if a.videoUploadBusy.Peek() || a.videoUploadCreateBusy.Peek() {
		return
	}
	dir := a.currentVideoUploadDirectoryPeek()
	if dir == nil || !dir.CanCreateChild {
		a.videoUploadError.Set("当前目录不允许新建子目录。")
		return
	}
	name := strings.TrimSpace(a.videoUploadCreateName.Peek())
	if name == "" || strings.ContainsAny(name, "/\\\x00") || name == "." || name == ".." {
		a.videoUploadError.Set("目录名称须为 1—255 字，且不能包含路径分隔符。")
		return
	}
	a.sequence++
	a.videoUploadCreateBusy.Set(true)
	a.videoUploadError.Set("")
	a.videoUploadNotice.Set("")
	a.videoUploadCreateReq.Set(videoUploadCreateDirRequest{
		Sequence: a.sequence,
		ParentID: dir.ID,
		Name:     name,
	})
}

func (a *App) performCreateVideoUploadDir(ctx context.Context, req videoUploadCreateDirRequest) (videoUploadCreateDirOutcome, error) {
	if req.Sequence == 0 {
		return videoUploadCreateDirOutcome{}, nil
	}
	uploader, ok := a.service.(videoUploader)
	if !ok {
		return videoUploadCreateDirOutcome{Sequence: req.Sequence, Error: "当前客户端未启用目录创建服务。"}, nil
	}
	created, err := uploader.CreateVideoUploadDirectory(ctx, req.ParentID, req.Name)
	if err != nil {
		var codedError publicCodeError
		if errors.As(err, &codedError) && codedError.PublicCode() == "forbidden" {
			return videoUploadCreateDirOutcome{Sequence: req.Sequence, Error: "当前账号无权在此目录下新建子目录。"}, nil
		}
		return videoUploadCreateDirOutcome{Sequence: req.Sequence, Error: "创建子目录失败，请确认目录名称未重复后重试。"}, nil
	}
	return videoUploadCreateDirOutcome{
		Sequence:  req.Sequence,
		Directory: created,
	}, nil
}

func (a *App) requestPickVideoFiles() {
	if a.videoUploadBusy.Peek() || a.videoUploadPickerBusy.Peek() {
		return
	}
	a.videoUploadError.Set("")
	a.videoUploadNotice.Set("")
	a.videoUploadPickerBusy.Set(true)
	a.sequence++
	seq := a.sequence
	a.videoUploadMu.Lock()
	a.videoUploadPendingPick[seq] = "files"
	a.videoUploadMu.Unlock()
	a.videoUploadPickerReq.Set(seq)
}

func (a *App) requestPickVideoFolder() {
	if a.videoUploadBusy.Peek() || a.videoUploadPickerBusy.Peek() {
		return
	}
	a.videoUploadError.Set("")
	a.videoUploadNotice.Set("")
	a.videoUploadPickerBusy.Set(true)
	a.sequence++
	seq := a.sequence
	a.videoUploadMu.Lock()
	a.videoUploadPendingPick[seq] = "folder"
	a.videoUploadMu.Unlock()
	a.videoUploadPickerReq.Set(seq)
}

func (a *App) performVideoUploadPick(_ context.Context, sequence uint64) (videoUploadPickOutcome, error) {
	if sequence == 0 {
		return videoUploadPickOutcome{}, nil
	}
	a.videoUploadMu.Lock()
	kind := a.videoUploadPendingPick[sequence]
	delete(a.videoUploadPendingPick, sequence)
	a.videoUploadMu.Unlock()
	if kind == "folder" {
		if a.chooseVideoDir == nil {
			return videoUploadPickOutcome{Sequence: sequence, Error: "当前环境无法打开文件夹选择窗口。"}, nil
		}
		folder, err := a.chooseVideoDir()
		if err != nil {
			return videoUploadPickOutcome{Sequence: sequence, Error: "无法选择成片文件夹，请重试。"}, nil
		}
		folder = strings.TrimSpace(folder)
		if folder == "" {
			return videoUploadPickOutcome{Sequence: sequence}, nil
		}
		files, scanErr := scanVideoFolder(folder)
		if scanErr != nil {
			return videoUploadPickOutcome{Sequence: sequence, Error: scanErr.Error()}, nil
		}
		return videoUploadPickOutcome{Sequence: sequence, Files: &pickedVideoFilesSnapshot{Files: files}}, nil
	}

	if a.chooseVideoFiles == nil {
		return videoUploadPickOutcome{Sequence: sequence, Error: "当前环境无法打开文件选择窗口。"}, nil
	}
	paths, err := a.chooseVideoFiles()
	if err != nil {
		return videoUploadPickOutcome{Sequence: sequence, Error: "无法选择成片文件，请重试。"}, nil
	}
	if len(paths) == 0 {
		return videoUploadPickOutcome{Sequence: sequence}, nil
	}
	files, err := inspectPickedVideoFiles(paths)
	if err != nil {
		return videoUploadPickOutcome{Sequence: sequence, Error: err.Error()}, nil
	}
	return videoUploadPickOutcome{Sequence: sequence, Files: &pickedVideoFilesSnapshot{Files: files}}, nil
}

func inspectPickedVideoFiles(paths []string) ([]pickedVideoFile, error) {
	out := make([]pickedVideoFile, 0, len(paths))
	for _, rawPath := range paths {
		cleaned := strings.TrimSpace(rawPath)
		if cleaned == "" {
			continue
		}
		name := filepath.Base(cleaned)
		if !strings.HasSuffix(strings.ToLower(name), ".mp4") {
			return nil, errors.New("成片上传只支持 MP4 文件，请移除非 MP4 文件后重试。")
		}
		info, err := os.Stat(cleaned)
		if err != nil || info.IsDir() {
			return nil, errors.New("所选成片文件不可读取，请重新选择。")
		}
		if info.Size() <= 0 {
			return nil, errors.New("成片文件大小不能为 0 字节。")
		}
		out = append(out, pickedVideoFile{
			LocalPath:    cleaned,
			FileName:     name,
			RelativePath: name,
			SizeBytes:    info.Size(),
		})
	}
	return out, nil
}

func scanVideoFolder(folderPath string) ([]pickedVideoFile, error) {
	rootName := filepath.Base(filepath.Clean(folderPath))
	var out []pickedVideoFile
	err := filepath.WalkDir(folderPath, func(currentPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(name), ".mp4") {
			return errors.New("所选文件夹包含非 MP4 文件，成片上传仅支持 MP4 文件或仅含 MP4 的文件夹。")
		}
		info, err := d.Info()
		if err != nil || info.Size() <= 0 {
			return errors.New("文件夹中存在不可读取或空文件，请检查后重试。")
		}
		rel, err := filepath.Rel(folderPath, currentPath)
		if err != nil {
			rel = name
		}
		relSlash := path.Join(rootName, filepath.ToSlash(rel))
		out = append(out, pickedVideoFile{
			LocalPath:    currentPath,
			FileName:     name,
			RelativePath: relSlash,
			SizeBytes:    info.Size(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("所选文件夹中未找到可上传的 MP4 成片文件。")
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RelativePath < out[j].RelativePath
	})
	return out, nil
}

func (a *App) appendVideoUploadFiles(files []pickedVideoFile) {
	if len(files) == 0 {
		return
	}
	current := a.videoUploadQueueItemsPeek()
	existing := make(map[string]struct{}, len(current))
	for _, item := range current {
		existing[item.LocalPath] = struct{}{}
	}
	added := 0
	firstAddedID := ""
	for _, file := range files {
		if _, dup := existing[file.LocalPath]; dup {
			continue
		}
		a.videoUploadNextItemID++
		id := fmt.Sprintf("vu-%d", a.videoUploadNextItemID)
		current = append(current, videoUploadQueueItem{
			ID:           id,
			LocalPath:    file.LocalPath,
			FileName:     file.FileName,
			RelativePath: file.RelativePath,
			SizeBytes:    file.SizeBytes,
			State:        "pending",
		})
		existing[file.LocalPath] = struct{}{}
		if firstAddedID == "" {
			firstAddedID = id
		}
		added++
	}
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: current})
	if firstAddedID != "" && a.videoUploadActiveID.Peek() == "" {
		a.videoUploadActiveID.Set(firstAddedID)
	}
	if added > 0 {
		a.videoUploadError.Set("")
		a.videoUploadNotice.Set(fmt.Sprintf("已添加 %d 个 MP4 成片到上传队列，请设置标签后发布。", added))
	} else {
		a.videoUploadNotice.Set("所选成片文件已在上传队列中。")
	}
}

func (a *App) videoUploadQueueItemsPeek() []videoUploadQueueItem {
	snap := a.videoUploadQueue.Peek()
	if snap == nil || len(snap.Items) == 0 {
		return nil
	}
	copied := make([]videoUploadQueueItem, len(snap.Items))
	for idx, item := range snap.Items {
		item.TagIDs = append([]string(nil), item.TagIDs...)
		copied[idx] = item
	}
	return copied
}

func (a *App) videoUploadSelectedSet() map[string]bool {
	ids := parseSelectedTagIDs(a.videoUploadSelectedIDs.Get())
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func (a *App) videoUploadSelectedSetPeek() map[string]bool {
	ids := parseSelectedTagIDs(a.videoUploadSelectedIDs.Peek())
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func (a *App) toggleVideoUploadSelect(itemID string) {
	ids := parseSelectedTagIDs(a.videoUploadSelectedIDs.Peek())
	next := make([]string, 0, len(ids)+1)
	found := false
	for _, existing := range ids {
		if existing == itemID {
			found = true
			continue
		}
		next = append(next, existing)
	}
	if !found {
		next = append(next, itemID)
	}
	a.videoUploadSelectedIDs.Set(strings.Join(next, ","))
	a.videoUploadActiveID.Set(itemID)
}

func (a *App) toggleVideoUploadSelectAll() {
	items := a.videoUploadQueueItemsPeek()
	if len(items) == 0 {
		a.videoUploadSelectedIDs.Set("")
		return
	}
	selected := a.videoUploadSelectedSetPeek()
	if len(selected) == len(items) {
		a.videoUploadSelectedIDs.Set("")
		return
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	a.videoUploadSelectedIDs.Set(strings.Join(ids, ","))
}

func (a *App) removeVideoUploadItem(itemID string) {
	if a.videoUploadBusy.Peek() {
		return
	}
	items := a.videoUploadQueueItemsPeek()
	next := make([]videoUploadQueueItem, 0, len(items))
	for _, item := range items {
		if item.ID == itemID {
			continue
		}
		next = append(next, item)
	}
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: next})
	a.pruneVideoUploadSelection(next)
}

func (a *App) removeSelectedVideoUploadItems() {
	if a.videoUploadBusy.Peek() {
		return
	}
	selected := a.videoUploadSelectedSetPeek()
	if len(selected) == 0 {
		return
	}
	items := a.videoUploadQueueItemsPeek()
	next := make([]videoUploadQueueItem, 0, len(items))
	for _, item := range items {
		if selected[item.ID] {
			continue
		}
		next = append(next, item)
	}
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: next})
	a.videoUploadSelectedIDs.Set("")
	a.pruneVideoUploadSelection(next)
}

func (a *App) clearRegisteredVideoUploadItems() {
	if a.videoUploadBusy.Peek() {
		return
	}
	items := a.videoUploadQueueItemsPeek()
	next := make([]videoUploadQueueItem, 0, len(items))
	for _, item := range items {
		if item.State == "registered" {
			continue
		}
		next = append(next, item)
	}
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: next})
	a.pruneVideoUploadSelection(next)
}

func (a *App) pruneVideoUploadSelection(items []videoUploadQueueItem) {
	exists := make(map[string]bool, len(items))
	for _, item := range items {
		exists[item.ID] = true
	}
	selected := parseSelectedTagIDs(a.videoUploadSelectedIDs.Peek())
	kept := make([]string, 0, len(selected))
	for _, id := range selected {
		if exists[id] {
			kept = append(kept, id)
		}
	}
	a.videoUploadSelectedIDs.Set(strings.Join(kept, ","))
	if active := a.videoUploadActiveID.Peek(); !exists[active] {
		if len(items) > 0 {
			a.videoUploadActiveID.Set(items[0].ID)
		} else {
			a.videoUploadActiveID.Set("")
		}
	}
}

func (a *App) videoUploadTagTargetIDs(reactive bool) []string {
	var snap *videoUploadQueueSnapshot
	var selectedRaw, activeID string
	if reactive {
		snap = a.videoUploadQueue.Get()
		selectedRaw = a.videoUploadSelectedIDs.Get()
		activeID = a.videoUploadActiveID.Get()
	} else {
		snap = a.videoUploadQueue.Peek()
		selectedRaw = a.videoUploadSelectedIDs.Peek()
		activeID = a.videoUploadActiveID.Peek()
	}
	if snap == nil || len(snap.Items) == 0 {
		return nil
	}
	exists := make(map[string]bool, len(snap.Items))
	for _, item := range snap.Items {
		exists[item.ID] = true
	}
	selected := parseSelectedTagIDs(selectedRaw)
	validSelected := make([]string, 0, len(selected))
	for _, id := range selected {
		if exists[id] {
			validSelected = append(validSelected, id)
		}
	}
	if len(validSelected) > 0 {
		return validSelected
	}
	if exists[activeID] {
		return []string{activeID}
	}
	return []string{snap.Items[0].ID}
}

func (a *App) videoUploadEditableTargets(reactive bool) []videoUploadQueueItem {
	targetIDs := a.videoUploadTagTargetIDs(reactive)
	if len(targetIDs) == 0 {
		return nil
	}
	targetSet := make(map[string]bool, len(targetIDs))
	for _, id := range targetIDs {
		targetSet[id] = true
	}
	var snap *videoUploadQueueSnapshot
	if reactive {
		snap = a.videoUploadQueue.Get()
	} else {
		snap = a.videoUploadQueue.Peek()
	}
	if snap == nil {
		return nil
	}
	out := make([]videoUploadQueueItem, 0, len(targetIDs))
	for _, item := range snap.Items {
		if targetSet[item.ID] && item.State != "registered" && item.RegistrationID == "" {
			out = append(out, item)
		}
	}
	return out
}

func sharedVideoUploadTags(items []videoUploadQueueItem) []string {
	if len(items) == 0 {
		return nil
	}
	common := append([]string(nil), items[0].TagIDs...)
	for _, item := range items[1:] {
		set := make(map[string]bool, len(item.TagIDs))
		for _, id := range item.TagIDs {
			set[id] = true
		}
		next := common[:0]
		for _, id := range common {
			if set[id] {
				next = append(next, id)
			}
		}
		common = next
	}
	return common
}

func (a *App) toggleVideoUploadTag(tagID string) {
	if a.videoUploadBusy.Peek() {
		return
	}
	editable := a.videoUploadEditableTargets(false)
	if len(editable) == 0 {
		return
	}
	common := sharedVideoUploadTags(editable)
	inCommon := false
	for _, id := range common {
		if id == tagID {
			inCommon = true
			break
		}
	}
	editableSet := make(map[string]bool, len(editable))
	for _, item := range editable {
		editableSet[item.ID] = true
	}
	items := a.videoUploadQueueItemsPeek()
	for idx := range items {
		if !editableSet[items[idx].ID] {
			continue
		}
		if inCommon {
			filtered := make([]string, 0, len(items[idx].TagIDs))
			for _, id := range items[idx].TagIDs {
				if id != tagID {
					filtered = append(filtered, id)
				}
			}
			items[idx].TagIDs = filtered
		} else {
			hasTag := false
			for _, id := range items[idx].TagIDs {
				if id == tagID {
					hasTag = true
					break
				}
			}
			if !hasTag {
				items[idx].TagIDs = append(items[idx].TagIDs, tagID)
			}
		}
	}
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: items})
}

func (a *App) clearVideoUploadCommonTags() {
	if a.videoUploadBusy.Peek() {
		return
	}
	editable := a.videoUploadEditableTargets(false)
	if len(editable) == 0 {
		return
	}
	common := sharedVideoUploadTags(editable)
	if len(common) == 0 {
		return
	}
	commonSet := make(map[string]bool, len(common))
	for _, id := range common {
		commonSet[id] = true
	}
	editableSet := make(map[string]bool, len(editable))
	for _, item := range editable {
		editableSet[item.ID] = true
	}
	items := a.videoUploadQueueItemsPeek()
	for idx := range items {
		if !editableSet[items[idx].ID] {
			continue
		}
		filtered := make([]string, 0, len(items[idx].TagIDs))
		for _, id := range items[idx].TagIDs {
			if !commonSet[id] {
				filtered = append(filtered, id)
			}
		}
		items[idx].TagIDs = filtered
	}
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: items})
}

func (a *App) videoUploadPublishCandidates(reactive bool) []videoUploadQueueItem {
	var snap *videoUploadQueueSnapshot
	var selectedRaw string
	if reactive {
		snap = a.videoUploadQueue.Get()
		selectedRaw = a.videoUploadSelectedIDs.Get()
	} else {
		snap = a.videoUploadQueue.Peek()
		selectedRaw = a.videoUploadSelectedIDs.Peek()
	}
	if snap == nil || len(snap.Items) == 0 {
		return nil
	}
	selected := parseSelectedTagIDs(selectedRaw)
	selectedSet := make(map[string]bool, len(selected))
	for _, id := range selected {
		selectedSet[id] = true
	}
	useSelected := false
	for _, item := range snap.Items {
		if selectedSet[item.ID] {
			useSelected = true
			break
		}
	}
	out := make([]videoUploadQueueItem, 0, len(snap.Items))
	for _, item := range snap.Items {
		if item.State == "registered" {
			continue
		}
		if useSelected && !selectedSet[item.ID] {
			continue
		}
		out = append(out, item)
	}
	return out
}

func (a *App) startVideoUploadPublish(onlyItemID string) {
	if !a.ServiceAvailable() || !a.signedIn.Peek() || a.videoUploadBusy.Peek() {
		return
	}
	var candidates []videoUploadQueueItem
	if onlyItemID != "" {
		for _, item := range a.videoUploadQueueItemsPeek() {
			if item.ID == onlyItemID && item.State != "registered" {
				candidates = append(candidates, item)
				break
			}
		}
	} else {
		candidates = a.videoUploadPublishCandidates(false)
	}
	if len(candidates) == 0 {
		a.videoUploadError.Set("当前没有待发布的成片文件。")
		return
	}
	var parentID int64
	dir := a.currentVideoUploadDirectoryPeek()
	for _, item := range candidates {
		if item.RegistrationID != "" {
			continue
		}
		if dir == nil || dir.ID >= 0 || !dir.CanUpload {
			a.videoUploadError.Set("请先选择允许上传的目标成片目录。")
			return
		}
		parentID = dir.ID
		if len(item.TagIDs) == 0 {
			a.videoUploadError.Set("请先为所有待发布成片选择至少一个成片标签。")
			a.videoUploadActiveID.Set(item.ID)
			return
		}
	}

	a.videoUploadStarted = time.Now()
	a.videoUploadTotal = 0
	a.videoUploadTransferred = 0
	specs := make([]VideoUploadItemSpec, 0, len(candidates))
	targetSet := make(map[string]bool, len(candidates))
	for _, item := range candidates {
		targetSet[item.ID] = true
		if item.RegistrationID == "" {
			a.videoUploadTotal += item.SizeBytes
		}
		specs = append(specs, VideoUploadItemSpec{
			RegistrationID: item.RegistrationID,
			QueueID:        item.ID,
			LocalPath:      item.LocalPath,
			FileName:       item.FileName,
			RelativePath:   item.RelativePath,
			SizeBytes:      item.SizeBytes,
			TagIDs:         append([]string(nil), item.TagIDs...),
		})
	}

	items := a.videoUploadQueueItemsPeek()
	for idx := range items {
		if targetSet[items[idx].ID] {
			items[idx].State = "queued"
			if items[idx].RegistrationID == "" {
				items[idx].UploadedBytes = 0
				items[idx].Message = "等待开始上传"
			} else {
				items[idx].Message = "等待核对登记"
			}
		}
	}
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: items})

	a.sequence++
	seq := a.sequence
	a.videoUploadMu.Lock()
	a.videoUploadPendingBatches[seq] = VideoUploadBatchRequest{
		ParentID: parentID,
		Items:    specs,
	}
	a.videoUploadMu.Unlock()

	a.videoUploadError.Set("")
	a.videoUploadNotice.Set("")
	a.videoUploadBusy.Set(true)
	a.videoUploadPublishSeq.Set(seq)
}

func (a *App) cancelVideoUploadBatch() {
	seq := a.videoUploadPublishSeq.Peek()
	a.videoUploadMu.Lock()
	defer a.videoUploadMu.Unlock()
	delete(a.videoUploadPendingBatches, seq)
	if a.videoUploadRunning == seq && a.videoUploadCancel != nil {
		a.videoUploadCancel()
	}
}

type videoUploadFinal struct {
	items map[string]VideoUploadProgress
}

func (a *App) performVideoUploadPublish(ctx context.Context, sequence uint64) (videoUploadPublishOutcome, error) {
	if sequence == 0 {
		return videoUploadPublishOutcome{}, nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	a.videoUploadMu.Lock()
	req, exists := a.videoUploadPendingBatches[sequence]
	delete(a.videoUploadPendingBatches, sequence)
	if exists {
		a.videoUploadRunning = sequence
		a.videoUploadCancel = cancel
	}
	a.videoUploadMu.Unlock()
	defer func() {
		cancel()
		a.videoUploadMu.Lock()
		defer a.videoUploadMu.Unlock()
		if a.videoUploadRunning == sequence {
			a.videoUploadRunning = 0
			a.videoUploadCancel = nil
		}
	}()
	result := videoUploadPublishOutcome{Sequence: sequence}
	if !exists {
		result.Notice = "已取消本批成片上传。"
		return result, nil
	}
	uploader, ok := a.service.(videoUploader)
	if !ok {
		result.Error = "当前客户端未启用成片上传服务。"
		return result, nil
	}
	final := &videoUploadFinal{items: make(map[string]VideoUploadProgress, len(req.Items))}
	result.final = final
	err := uploader.UploadVideoBatch(runCtx, req, func(progress VideoUploadProgress) {
		final.items[progress.QueueID] = progress
		a.postUI(func() {
			if a.videoUploadPublishSeq.Peek() == sequence && a.videoUploadBusy.Peek() {
				a.applyVideoUploadProgress(progress)
			}
		})
	})
	var registered, uncertain int
	for _, item := range req.Items {
		last := final.items[item.QueueID]
		if last.Stage == "registered" && last.ResourceID > 0 {
			registered++
		}
		if last.Stage == "unconfirmed" {
			uncertain++
		}
	}
	switch {
	case uncertain > 0:
		result.Error = fmt.Sprintf("已登记 %d 项，%d 项待确认。点击核对登记可查询原任务。", registered, uncertain)
	case errors.Is(err, context.Canceled):
		result.Notice = "已取消本批成片上传。"
	case err != nil:
		result.Error = videoUploadPublishFailureMessage(err)
	case registered != len(req.Items):
		result.Error = "部分成片尚未确认登记，请检查队列。"
	default:
		result.Notice = fmt.Sprintf("已成功发布 %d 个成片，已进入成片审核。", registered)
	}
	return result, nil
}

// A batch may fail before per-file progress starts. Settle all queued rows,
// including when the async result reaches the UI before the last progress post.
func (a *App) finishVideoUpload(result videoUploadPublishOutcome) {
	items := a.videoUploadQueueItemsPeek()
	for i := range items {
		item := &items[i]
		if result.final != nil {
			if progress, ok := result.final.items[item.ID]; ok {
				a.updateVideoUploadItem(item, progress)
			}
		}
		switch item.State {
		case "queued", "waiting_admission", "uploading", "validating":
			if item.RegistrationID != "" {
				item.State = "unconfirmed"
				item.Message = "等待核对云端登记"
			} else if result.Error != "" {
				item.State = "failed"
				item.Message = result.Error
			} else {
				item.State = "aborted"
				item.Message = "已取消，可重新发布"
			}
		}
	}
	a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: items})
}

func (a *App) applyVideoUploadProgress(progress VideoUploadProgress) {
	items := a.videoUploadQueueItemsPeek()
	for i := range items {
		if items[i].ID == progress.QueueID {
			a.updateVideoUploadItem(&items[i], progress)
			a.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: items})
			return
		}
	}
}

func (a *App) updateVideoUploadItem(item *videoUploadQueueItem, progress VideoUploadProgress) {
	if item.State == "registered" {
		return
	}
	if progress.Stage == "registered" && progress.ResourceID <= 0 {
		return
	}
	if progress.Stage == "registered" && item.RegistrationID == "" && item.State == "waiting_admission" {
		// A duplicate was already registered, so these bytes need no transfer.
		a.videoUploadTotal = max(0, a.videoUploadTotal-item.SizeBytes)
	}
	if progress.Stage == "uploading" && progress.UploadedBytes > item.UploadedBytes {
		a.videoUploadTransferred += progress.UploadedBytes - item.UploadedBytes
	}
	item.RegistrationID = progress.RegistrationID
	item.State = progress.Stage
	if progress.UploadedBytes > 0 {
		item.UploadedBytes = progress.UploadedBytes
	}
	if progress.TotalBytes > 0 {
		item.SizeBytes = progress.TotalBytes
	}
	if progress.ResourceID > 0 {
		item.ResourceID = progress.ResourceID
	}
	switch progress.Stage {
	case "waiting_admission":
		item.Message = "正在申请上传许可…"
	case "uploading":
		pct := 0
		if item.SizeBytes > 0 {
			pct = int(item.UploadedBytes * 100 / item.SizeBytes)
			if pct > 100 {
				pct = 100
			}
		}
		item.Message = fmt.Sprintf("上传中 %d%%", pct)
	case "unconfirmed":
		item.Message = "已传完，云端登记待确认"
	case "validating":
		item.Message = "字节已上传，等待云端成片登记…"
	case "registered":
		if item.ResourceID > 0 {
			item.Message = fmt.Sprintf("成片已登记 #%d", item.ResourceID)
		} else {
			item.Message = "成片已登记"
		}
	case "aborted":
		item.Message = "已取消，可重新发布"
	case "failed":
		if progress.Error != "" {
			item.Message = progress.Error
		} else {
			item.Message = "上传失败，可重试"
		}
	}
}

func videoUploadPublishFailureMessage(err error) string {
	var codedError publicCodeError
	if errors.As(err, &codedError) {
		switch codedError.PublicCode() {
		case "unauthorized":
			return "登录状态已失效，请重新登录后再发布成片。"
		case "forbidden":
			return "当前账号无权向目标目录上传成片。"
		case "rate_limited":
			return "上传节点正忙，请稍后重试。"
		case "transport", "timeout":
			return "上传连接中断，请检查网络后重试。"
		}
	}
	return "部分或全部成片未能完成发布，请查看队列中的失败原因后重试。"
}

const (
	videoUploadBottomBarHeight   = 58
	videoUploadInspectorWidth    = 340
	videoUploadInspectorCompact  = 296
	videoUploadCompactBreakpoint = 940
)

func videoUploadTagLabelMap(snap *videoUploadWorkspaceSnapshot) map[string]string {
	labels := make(map[string]string)
	if snap == nil {
		return labels
	}
	for _, group := range snap.TagGroups {
		for _, opt := range group.Options {
			labels[opt.ID] = opt.Label
		}
	}
	return labels
}

func (a *App) videoUploadPage() {
	container := ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Background(shellCanvasBg),
	)
	containerSize := container.Size()
	container.Children(func() {
		ui.Dynamic(func() {
			snap := a.videoUploadQueue.Get()
			if snap == nil || len(snap.Items) == 0 {
				a.videoUploadEmptyWorkspace()
				return
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.MinWidth(0),
				s.Background(shellCanvasBg),
			).Children(func() {
				a.videoUploadMainPane()
				a.videoUploadInspectorPane(containerSize)
			})
		})
	})
}

func (a *App) videoUploadHeaderHeightAttr() s.Attr {
	bar := ui.Current().TitleBar()
	return s.Dynamic(func() s.Attr {
		height := float32(windowBandMinHeight)
		if a.sidebarExpanded.Get() && a.previewMaterial.Get() == nil {
			height = windowControlsBandHeight(bar.Get())
		}
		return s.Height(height)
	})
}

func (a *App) videoUploadEmptyWorkspace() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Background(shellCanvasBg),
	).Children(func() {
		a.videoUploadEmptyHeader()
		a.videoUploadBanners()

		ui.Box().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Height(0),
			s.MinWidth(0),
			s.Position(s.Relative),
		).Children(func() {
			a.videoUploadEmptyHeroStage()
			a.videoUploadEmptyHeaderOverlays()
		})
	})
}

func (a *App) videoUploadEmptyHeader() {
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Gap(10),
		s.Padding(0, 22),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(shellHairline),
		a.videoUploadHeaderHeightAttr(),
	).Children(func() {
		ui.Text("上传成片").Style(
			s.FontSize(14),
			s.FontWeight(s.Semibold),
			s.NoWrap(true),
		)

		ui.Box().Style(
			s.Width(1),
			s.Height(14),
			s.NoShrink(true),
			s.Background(shellHairline),
		)

		ui.Dynamic(func() {
			snap := a.videoUploadWorkspace.Get()
			dir := a.currentVideoUploadDirectory()
			busy := a.videoUploadBusy.Get()
			loading := a.videoUploadLoading.Get()

			dirLabel := "资源库/成片库"
			if dir != nil {
				if dir.RelativePath != "" {
					dirLabel = dir.RelativePath
				} else if dir.Name != "" {
					dirLabel = dir.Name
				}
			} else if loading {
				dirLabel = "正在读取成片目录…"
			}

			ui.ButtonBase().Label("选择成片目标目录").Style(
				s.Height(28),
				s.Padding(0, 9),
				s.Radius(7),
				s.Align(s.Center),
				s.Gap(6),
				s.Background(s.Transparent),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Disabled(func() bool { return busy || loading || snap == nil || len(snap.Directories) == 0 }).Children(func() {
				studioIcon("folder").Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
				ui.Text("目标目录").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				ui.Text(dirLabel).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
				studioIcon("chevron-down").Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			}).OnClick(func() {
				next := !a.videoUploadDirMenuOpen.Peek()
				a.videoUploadDirMenuOpen.Set(next)
				if next {
					a.videoUploadCreateOpen.Set(false)
				}
			})

			if dir != nil && !dir.CanUpload {
				ui.Text("不可上传").Style(s.FontSize(11), s.TextColor(shellDangerSoftText), s.NoWrap(true))
			}
		})

		ui.Spacer()

		ui.Dynamic(func() {
			snap := a.videoUploadWorkspace.Get()
			dir := a.currentVideoUploadDirectory()
			busy := a.videoUploadBusy.Get()

			if snap != nil && snap.DefaultDirectoryID < 0 && dir != nil && dir.ID != snap.DefaultDirectoryID {
				ui.ButtonBase().Label("返回默认目录").Style(
					s.Height(28),
					s.Padding(0, 9),
					s.Radius(7),
					s.Align(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Disabled(func() bool { return busy }).Children(func() {
					ui.Text("默认目录").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				}).OnClick(func() {
					a.videoUploadDirID.Set(snap.DefaultDirectoryID)
					a.videoUploadDirMenuOpen.Set(false)
				})
			}

			ui.ButtonBase().Label("新建子目录").Style(
				s.Height(28),
				s.Padding(0, 10),
				s.Radius(7),
				s.Gap(5),
				s.Align(s.Center),
				s.Background(s.Transparent),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Disabled(func() bool { return busy || dir == nil || !dir.CanCreateChild }).Children(func() {
				studioIcon("folder-plus").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
				ui.Text("新建子目录").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
			}).OnClick(func() {
				next := !a.videoUploadCreateOpen.Peek()
				a.videoUploadCreateOpen.Set(next)
				if next {
					a.videoUploadDirMenuOpen.Set(false)
				}
			})
		})

		ui.ButtonBase().Label("刷新目录与标签").Tooltip("刷新目录与标签").Style(
			s.Width(28),
			s.Height(28),
			s.Radius(7),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(shellCanvasHover)),
			s.Dynamic(a.interactiveCursorAttr),
		).Disabled(func() bool { return a.videoUploadBusy.Get() || a.videoUploadLoading.Get() }).Children(func() {
			studioIcon("refresh").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
		}).OnClick(a.refreshVideoUploadWorkspace)
	})
}

func (a *App) videoUploadEmptyHeaderOverlays() {
	ui.Dynamic(func() {
		snap := a.videoUploadWorkspace.Get()
		dir := a.currentVideoUploadDirectory()

		if a.videoUploadDirMenuOpen.Get() && snap != nil && len(snap.Directories) > 0 {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(98),
				s.Top(6),
				s.ZIndex(10),
				s.Width(320),
				s.Radius(9),
				s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.RGBA(0, 0, 0, 0.36)}),
			).Children(func() {
				a.videoUploadDirectoryTreeList(snap, dir)
			})
		}

		if a.videoUploadCreateOpen.Get() {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Right(22),
				s.Top(6),
				s.ZIndex(10),
				s.Width(320),
				s.Radius(9),
				s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.RGBA(0, 0, 0, 0.36)}),
			).Children(func() {
				a.videoUploadCreateDirForm()
			})
		}
	})
}

func (a *App) videoUploadEmptyHeroStage() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(0, 32, 44, 32),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(12),
	).Children(func() {
		ui.Box().Style(
			s.Width(54),
			s.Height(54),
			s.Radius(15),
			s.Background(s.LightDark(s.RGBA(59, 130, 246, 0.10), s.RGBA(96, 165, 250, 0.12))),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			studioIcon("upload").Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.Accent))
		})

		ui.Text("导入待发布成片").Style(
			s.FontSize(19),
			s.FontWeight(s.Semibold),
			s.NoWrap(true),
		)

		ui.Text("支持本地 MP4 文件或仅含 MP4 的文件夹，导入后批量设置标签即可发布。").Style(
			s.FontSize(13),
			s.TextColor(s.Palette.TextMuted),
			s.TextAlign(s.Center),
			s.MaxWidth(460),
		)

		ui.Row().Style(
			s.Margin(8, 0, 0, 0),
			s.Align(s.Center),
			s.Gap(10),
		).Children(func() {
			ui.ButtonBase().Label("选择 MP4 文件").Style(
				s.Height(36),
				s.Padding(0, 20),
				s.Radius(18),
				s.Gap(7),
				s.Align(s.Center),
				s.Background(shellPrimaryPillBg),
				s.TextColor(shellPrimaryPillText),
				s.Hover(s.Background(shellPrimaryPillHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Disabled(func() bool { return a.videoUploadBusy.Get() || a.videoUploadPickerBusy.Get() }).Children(func() {
				studioIcon("upload").Style(s.Width(14), s.Height(14), s.TextColor(shellPrimaryPillText))
				ui.Text("选择 MP4 文件").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(shellPrimaryPillText), s.NoWrap(true))
			}).OnClick(a.requestPickVideoFiles)

			ui.ButtonBase().Label("选择成片文件夹").Style(
				s.Height(36),
				s.Padding(0, 18),
				s.Radius(18),
				s.Gap(7),
				s.Align(s.Center),
				s.BorderWidth(1),
				s.BorderColor(shellInputBorder),
				s.Background(shellCanvasBg),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Disabled(func() bool { return a.videoUploadBusy.Get() || a.videoUploadPickerBusy.Get() }).Children(func() {
				studioIcon("folder").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
				ui.Text("选择文件夹").Style(s.FontSize(13), s.FontWeight(s.Medium), s.NoWrap(true))
			}).OnClick(a.requestPickVideoFolder)
		})

		ui.Row().Style(
			s.Margin(6, 0, 0, 0),
			s.Align(s.Center),
			s.Gap(8),
		).Children(func() {
			ui.Text("仅支持 MP4").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text("·").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text("支持批量打标").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text("·").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text("登记后自动进入审核").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (a *App) videoUploadMainPane() {
	ui.Column().Style(
		s.Grow(1),
		s.Width(0),
		s.MinWidth(380),
		s.Height(s.Fill),
		s.Background(shellCanvasBg),
	).Children(func() {
		a.videoUploadToolbar()
		a.videoUploadBanners()
		a.videoUploadQueueArea()
		a.videoUploadBottomBar()
	})
}

func (a *App) videoUploadToolbar() {
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Padding(0, 22),
		s.Align(s.Center),
		s.Gap(10),
		s.NoShrink(true),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(shellHairline),
		a.videoUploadHeaderHeightAttr(),
	).Children(func() {
		ui.Text("上传成片").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.NoWrap(true))
		ui.Dynamic(func() {
			snap := a.videoUploadQueue.Get()
			var items []videoUploadQueueItem
			if snap != nil {
				items = snap.Items
			}
			if len(items) == 0 {
				return
			}
			missingTags := 0
			for _, item := range items {
				if item.State != "registered" && len(item.TagIDs) == 0 {
					missingTags++
				}
			}
			ui.Text(fmt.Sprintf("%d 个文件", len(items))).Style(
				s.FontSize(12),
				s.TextColor(s.Palette.TextMuted),
				s.NoWrap(true),
			)
			if missingTags > 0 {
				ui.Text(fmt.Sprintf("· %d 项待选标签", missingTags)).Style(
					s.FontSize(11),
					s.TextColor(shellDangerSoftText),
					s.NoWrap(true),
				)
			}
		})
		ui.Spacer()
		ui.ButtonBase().Label("选择 MP4 文件").Style(
			s.Height(28),
			s.Padding(0, 11),
			s.Radius(14),
			s.Gap(5),
			s.Align(s.Center),
			s.BorderWidth(1),
			s.BorderColor(shellCardBorder),
			s.Background(shellCardBg),
			s.Hover(s.Background(shellCanvasHover)),
			s.Dynamic(a.interactiveCursorAttr),
		).Disabled(func() bool { return a.videoUploadBusy.Get() || a.videoUploadPickerBusy.Get() }).Children(func() {
			studioIcon("plus").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Text))
			ui.Text("添加 MP4").Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
		}).OnClick(a.requestPickVideoFiles)
		ui.ButtonBase().Label("选择成片文件夹").Style(
			s.Height(28),
			s.Padding(0, 10),
			s.Radius(14),
			s.Gap(5),
			s.Align(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(shellCanvasHover)),
			s.Dynamic(a.interactiveCursorAttr),
		).Disabled(func() bool { return a.videoUploadBusy.Get() || a.videoUploadPickerBusy.Get() }).Children(func() {
			studioIcon("folder").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
			ui.Text("文件夹").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
		}).OnClick(a.requestPickVideoFolder)
		ui.ButtonBase().Label("刷新目录与标签").Tooltip("刷新目录与标签").Style(
			s.Width(28),
			s.Height(28),
			s.Radius(7),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(shellCanvasHover)),
			s.Dynamic(a.interactiveCursorAttr),
		).Disabled(func() bool { return a.videoUploadBusy.Get() || a.videoUploadLoading.Get() }).Children(func() {
			studioIcon("refresh").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
		}).OnClick(a.refreshVideoUploadWorkspace)
	})
}

func (a *App) videoUploadBanners() {
	ui.Dynamic(func() {
		errText := a.videoUploadError.Get()
		if errText != "" {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(8, 24),
				s.Align(s.Center),
				s.Gap(10),
				s.NoShrink(true),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(shellHairline),
				s.Background(shellDangerSoftBg),
			).Children(func() {
				ui.Text(errText).Style(s.Grow(1), s.FontSize(12), s.TextColor(shellDangerSoftText))
				ui.ButtonBase().Label("关闭错误提示").Style(
					s.Width(22),
					s.Height(22),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Hover(s.Background(shellDangerSoftHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("close").Style(s.Width(12), s.Height(12), s.TextColor(shellDangerSoftText))
				}).OnClick(func() { a.videoUploadError.Set("") })
			})
		}
		notice := a.videoUploadNotice.Get()
		if notice != "" {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(8, 24),
				s.Align(s.Center),
				s.Gap(10),
				s.NoShrink(true),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(shellHairline),
				s.Background(shellCardBg),
			).Children(func() {
				studioIcon("check").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
				ui.Text(notice).Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Text))
				ui.ButtonBase().Label("关闭提示").Style(
					s.Width(22),
					s.Height(22),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("close").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				}).OnClick(func() { a.videoUploadNotice.Set("") })
			})
		}
	})
}

func (a *App) videoUploadQueueArea() {
	ui.Column().Style(
		s.Grow(1),
		s.Width(s.Fill),
		s.Height(0),
		s.MinWidth(0),
	).Children(func() {
		ui.Dynamic(func() {
			snap := a.videoUploadQueue.Get()
			var items []videoUploadQueueItem
			if snap != nil {
				items = snap.Items
			}
			if len(items) == 0 {
				return
			}

			selected := a.videoUploadSelectedSet()
			activeID := a.videoUploadActiveID.Get()
			busy := a.videoUploadBusy.Get()
			workspace := a.videoUploadWorkspace.Get()
			tagLabels := videoUploadTagLabelMap(workspace)
			hasRegistered := false
			for _, item := range items {
				if item.State == "registered" {
					hasRegistered = true
					break
				}
			}

			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(36),
				s.Padding(0, 22),
				s.Align(s.Center),
				s.Gap(10),
				s.NoShrink(true),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(shellHairline),
			).Children(func() {
				allSelected := len(selected) == len(items)
				selectLabel := "全选"
				if allSelected {
					selectLabel = "取消全选"
				}
				ui.ButtonBase().Label(selectLabel).Style(
					s.Height(24),
					s.Padding(0, 8),
					s.Radius(6),
					s.Gap(6),
					s.Align(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					ui.Box().Style(
						s.Width(14),
						s.Height(14),
						s.Radius(4),
						s.BorderWidth(1),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Dynamic(func() s.Attr {
							if allSelected {
								return s.Of(s.Background(shellPrimaryPillBg), s.BorderColor(shellPrimaryPillBg))
							}
							return s.Of(s.Background(s.Transparent), s.BorderColor(shellInputBorder))
						}),
					).Children(func() {
						if allSelected {
							studioIcon("check").Style(s.Width(9), s.Height(9), s.TextColor(shellPrimaryPillText))
						}
					})
					ui.Text(selectLabel).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				}).OnClick(a.toggleVideoUploadSelectAll)

				if len(selected) > 0 {
					ui.Text(fmt.Sprintf("已选 %d 项", len(selected))).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
					ui.ButtonBase().Label("移除所选成片").Style(
						s.Height(24),
						s.Padding(0, 8),
						s.Radius(6),
						s.Background(s.Transparent),
						s.Hover(s.Background(shellDangerSoftBg)),
						s.Dynamic(a.interactiveCursorAttr),
					).Disabled(func() bool { return busy }).Children(func() {
						ui.Text("移除所选").Style(s.FontSize(12), s.TextColor(shellDangerSoftText), s.NoWrap(true))
					}).OnClick(a.removeSelectedVideoUploadItems)
				} else {
					ui.Text("点击卡片可在右侧编辑标签，勾选可批量处理").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				}
				ui.Spacer()
				if hasRegistered {
					ui.ButtonBase().Label("清除已发布记录").Style(
						s.Height(24),
						s.Padding(0, 8),
						s.Radius(6),
						s.Background(s.Transparent),
						s.Hover(s.Background(shellCanvasHover)),
						s.Dynamic(a.interactiveCursorAttr),
					).Disabled(func() bool { return busy }).Children(func() {
						ui.Text("清除已发布").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
					}).OnClick(a.clearRegisteredVideoUploadItems)
				}
			})

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(0)).Children(func() {
				a.videoUploadCardGrid(items, selected, activeID, busy, tagLabels)
			})
		})
	})
}

type videoUploadCardGridLayout struct {
	Columns int
	Compact bool
}

func (a *App) videoUploadCardGrid(
	items []videoUploadQueueItem,
	selected map[string]bool,
	activeID string,
	busy bool,
	tagLabels map[string]string,
) {
	windowSize := ui.Current().Size()
	ui.Box().Style(s.Width(s.Fill), s.Padding(16, 20, 24, 20)).Children(func() {
		grid := ui.Column().Style(s.Width(s.Fill), s.Align(s.Stretch))
		gridSize := grid.Size()
		grid.Children(func() {
			ui.DynamicOn(func() videoUploadCardGridLayout {
				availableWidth := gridSize.Get().Width
				if availableWidth <= 0 {
					reserved := float32(40) + float32(videoUploadInspectorWidth)
					if a.sidebarExpanded.Get() {
						reserved += sidebarWidth
					}
					availableWidth = windowSize.Get().Width - reserved
				}
				compact := availableWidth < 520
				gridGap := float32(14)
				targetCardWidth := float32(228)
				if compact {
					gridGap = 12
					targetCardWidth = 188
				}
				return videoUploadCardGridLayout{
					Columns: max(1, int((availableWidth+gridGap)/targetCardWidth)),
					Compact: compact,
				}
			}, func(layout videoUploadCardGridLayout) {
				gridGap := float32(14)
				if layout.Compact {
					gridGap = 12
				}
				type cardEntry struct {
					Item     videoUploadQueueItem
					IsActive bool
				}
				columns := make([][]cardEntry, layout.Columns)
				for idx, item := range items {
					col := idx % layout.Columns
					isActive := activeID == item.ID || (activeID == "" && idx == 0)
					columns[col] = append(columns[col], cardEntry{
						Item:     item,
						IsActive: isActive,
					})
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(gridGap), s.Align(s.Start)).Children(func() {
					for _, colEntries := range columns {
						entries := colEntries
						ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(gridGap)).Children(func() {
							ui.For(entries, func(entry cardEntry) string { return entry.Item.ID }, func(entry cardEntry) {
								a.videoUploadQueueCard(entry.Item, selected[entry.Item.ID], entry.IsActive, busy, tagLabels)
							})
						})
					}
				})
			})
		})
	})
}

func videoUploadCardStageStatusPill(item videoUploadQueueItem) (string, s.Color, s.Color) {
	text, textColor := videoUploadStateBadge(item)
	switch item.State {
	case "registered":
		return text, s.RGBA(22, 163, 74, 0.24), s.Hex("#4ade80")
	case "failed":
		return text, shellDangerSoftBg, shellDangerSoftText
	case "uploading", "waiting_admission", "validating":
		return text, s.RGBA(59, 130, 246, 0.24), s.Hex("#93c5fd")
	default:
		_ = textColor
		return text, s.RGBA(18, 19, 22, 0.74), s.Hex("#e4e4e7")
	}
}

func (a *App) videoUploadQueueCard(item videoUploadQueueItem, isSelected, isActive, busy bool, tagLabels map[string]string) {
	hovered := ui.NewSignal(false)
	clipIconColor := materialIconColor("video")
	switch item.State {
	case "registered":
		clipIconColor = s.Hex("#22c55e")
	case "failed":
		clipIconColor = shellDangerSoftText
	case "uploading", "waiting_admission", "validating":
		clipIconColor = s.Palette.Accent
	}

	card := ui.Column().Label("编辑成片："+item.FileName).Style(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Radius(12),
		s.Background(shellCardBg),
		s.Overflow(s.Clip),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if isSelected {
				return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Text))
			}
			if isActive {
				return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
			}
			if hovered.Get() {
				return s.Of(s.BorderWidth(1), s.BorderColor(shellInputBorder))
			}
			return s.Of(s.BorderWidth(1), s.BorderColor(shellCardBorder))
		}),
	).OnHover(func(in bool) {
		hovered.Set(in)
	}).OnClick(func() {
		a.videoUploadActiveID.Set(item.ID)
	})

	card.Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.AspectRatio(16.0/10.0),
			s.Position(s.Relative),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Background(shellCardHeaderBg),
			s.Overflow(s.Clip),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(shellHairline),
		).Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
				studioIcon("video").Style(s.Width(32), s.Height(32), s.TextColor(clipIconColor))
				if item.State == "uploading" && item.SizeBytes > 0 {
					pct := item.UploadedBytes * 100 / item.SizeBytes
					if pct > 100 {
						pct = 100
					}
					ui.Text(fmt.Sprintf("%d%%", pct)).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.NoWrap(true))
				} else {
					ui.Text("MP4").Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				}
			})

			ui.ButtonBase().Label("勾选成片："+item.FileName).Style(
				s.Position(s.Absolute),
				s.Left(8),
				s.Top(8),
				s.ZIndex(2),
				s.Width(22),
				s.Height(22),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Dynamic(a.interactiveCursorAttr),
				s.Dynamic(func() s.Attr {
					if isSelected {
						return s.Of(
							s.Background(s.Hex("#ffffff")),
							s.BorderWidth(1),
							s.BorderColor(s.RGBA(0, 0, 0, 0.14)),
							s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, 0.28)}),
						)
					}
					if hovered.Get() {
						return s.Of(
							s.Background(s.RGBA(24, 24, 27, 0.76)),
							s.BorderWidth(1.5),
							s.BorderColor(s.RGBA(255, 255, 255, 0.55)),
						)
					}
					return s.Of(
						s.Background(s.RGBA(24, 24, 27, 0.56)),
						s.BorderWidth(1.2),
						s.BorderColor(s.RGBA(255, 255, 255, 0.28)),
					)
				}),
				s.Hover(s.BorderColor(s.Hex("#ffffff"))),
			).Children(func() {
				if isSelected {
					studioIcon("check").Style(s.Width(13), s.Height(13), s.TextColor(s.Hex("#18181b")))
				}
			}).OnClick(func() {
				a.toggleVideoUploadSelect(item.ID)
			})

			if !busy {
				ui.ButtonBase().Label("移除队列项："+item.FileName).Tooltip("移出队列").Style(
					s.Position(s.Absolute),
					s.Right(8),
					s.Top(8),
					s.ZIndex(2),
					s.Width(22),
					s.Height(22),
					s.Radius(7),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.RGBA(24, 24, 27, 0.58)),
					s.Hover(s.Background(s.RGBA(24, 24, 27, 0.88))),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("close").Style(s.Width(11), s.Height(11), s.TextColor(s.Hex("#e4e4e7")))
				}).OnClick(func() {
					a.removeVideoUploadItem(item.ID)
				})
			}

			sizeText := formatMaterialSize(item.SizeBytes)
			statusText, statusBg, statusFg := videoUploadCardStageStatusPill(item)
			ui.Row().Style(
				s.Position(s.Absolute),
				s.Left(8),
				s.Right(8),
				s.Bottom(8),
				s.ZIndex(1),
				s.Gap(6),
				s.Align(s.Center),
			).Children(func() {
				if sizeText != "" {
					ui.Box().Style(
						s.Padding(2, 6),
						s.Radius(5),
						s.Background(s.RGBA(18, 19, 22, 0.74)),
						s.NoShrink(true),
					).Children(func() {
						ui.Text(sizeText).Style(s.FontSize(10), s.TextColor(s.Hex("#f4f4f5")), s.NoWrap(true))
					})
				}
				ui.Spacer()
				ui.Box().Style(
					s.Padding(2, 6),
					s.Radius(5),
					s.Background(statusBg),
					s.NoShrink(true),
				).Children(func() {
					ui.Text(statusText).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(statusFg), s.NoWrap(true))
				})
			})

			if (item.State == "uploading" || item.State == "validating") && item.SizeBytes > 0 {
				ratio := float64(item.UploadedBytes) / float64(item.SizeBytes)
				if item.State == "validating" {
					ratio = 1
				}
				if ratio < 0 {
					ratio = 0
				}
				if ratio > 1 {
					ratio = 1
				}
				ui.ProgressBar(func() float64 { return ratio }).Style(
					s.Position(s.Absolute),
					s.Left(0),
					s.Right(0),
					s.Bottom(0),
					s.ZIndex(2),
					s.Height(3),
				)
			}
		})

		ui.Column().Style(
			s.Width(s.Fill),
			s.MinWidth(0),
			s.Padding(10, 11, 11, 11),
			s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(20), s.Gap(6), s.Align(s.Center)).Children(func() {
				studioIcon("video").Style(s.Width(14), s.Height(14), s.Shrink(0), s.TextColor(clipIconColor))
				ui.Text(item.FileName).Style(
					s.Grow(1),
					s.Width(0),
					s.MinWidth(0),
					s.SingleLine(true),
					s.FontSize(13),
					s.FontWeight(s.Medium),
					s.TextColor(s.Palette.Text),
				)
			})

			if item.RelativePath != "" && item.RelativePath != item.FileName {
				folderHint := path.Dir(item.RelativePath)
				if folderHint != "" && folderHint != "." {
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4), s.Align(s.Center)).Children(func() {
						studioIcon("folder").Style(s.Width(11), s.Height(11), s.Shrink(0), s.TextColor(s.Palette.TextMuted))
						ui.Text(folderHint).Style(
							s.Grow(1),
							s.Width(0),
							s.MinWidth(0),
							s.SingleLine(true),
							s.FontSize(11),
							s.TextColor(s.Palette.TextMuted),
						)
					})
				}
			}

			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(22), s.Gap(5), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
				if len(item.TagIDs) > 0 {
					visibleCount := min(len(item.TagIDs), maxCardVisibleTags)
					for _, tagID := range item.TagIDs[:visibleCount] {
						label := tagLabels[tagID]
						if label == "" {
							label = "#" + tagID
						}
						ui.Box().Style(
							s.Padding(2, 7),
							s.Radius(5),
							s.Background(shellCanvasHover),
							s.BorderWidth(1),
							s.BorderColor(shellCardBorder),
							s.MaxWidth(84),
							s.Overflow(s.Clip),
						).Children(func() {
							ui.Text(label).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					}
					if hidden := len(item.TagIDs) - visibleCount; hidden > 0 {
						ui.Box().Style(
							s.Padding(2, 6),
							s.Radius(5),
							s.Background(shellCanvasActive),
							s.NoShrink(true),
						).Children(func() {
							ui.Text(fmt.Sprintf("+%d", hidden)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
						})
					}
				} else {
					ui.Box().Style(
						s.Width(5),
						s.Height(5),
						s.Radius(3),
						s.NoShrink(true),
						s.Background(shellDangerSoftText),
					)
					ui.Text("待选标签").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})

			if item.Message != "" && (item.State == "failed" || item.State == "aborted" || item.State == "unconfirmed" || item.State == "validating") {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
					msgColor := s.Palette.TextMuted
					if item.State == "failed" {
						msgColor = shellDangerSoftText
					}
					ui.Text(item.Message).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.SingleLine(true), s.FontSize(11), s.TextColor(msgColor))
					if !busy && (item.State == "failed" || item.State == "aborted" || item.State == "unconfirmed") {
						retry := "重试"
						if item.RegistrationID != "" {
							retry = "核对登记"
						}
						ui.ButtonBase().Label(retry+"："+item.FileName).Style(
							s.Height(22),
							s.Padding(0, 8),
							s.Radius(11),
							s.NoShrink(true),
							s.BorderWidth(1),
							s.BorderColor(shellCardBorder),
							s.Background(s.Transparent),
							s.Hover(s.Background(shellCanvasHover)),
							s.Dynamic(a.interactiveCursorAttr),
						).Children(func() {
							ui.Text(retry).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.NoWrap(true))
						}).OnClick(func() {
							a.startVideoUploadPublish(item.ID)
						})
					}
				})
			}
		})
	})
}

func (a *App) videoUploadBottomBar() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(videoUploadBottomBarHeight),
		s.Padding(0, 22),
		s.Align(s.Center),
		s.Gap(12),
		s.NoShrink(true),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(shellHairline),
		s.Background(shellCanvasBg),
	).Children(func() {
		ui.Dynamic(func() {
			dir := a.currentVideoUploadDirectory()
			snap := a.videoUploadQueue.Get()
			var items []videoUploadQueueItem
			if snap != nil {
				items = snap.Items
			}
			registeredCount := 0
			var pendingBytes int64
			for _, item := range items {
				if item.State == "registered" {
					registeredCount++
				} else {
					pendingBytes += item.SizeBytes
				}
			}

			dirLabel := "资源库/成片库"
			dirColor := s.Palette.TextMuted
			if dir != nil {
				if dir.RelativePath != "" {
					dirLabel = dir.RelativePath
				} else if dir.Name != "" {
					dirLabel = dir.Name
				}
				if !dir.CanUpload {
					dirColor = shellDangerSoftText
				}
			}

			summary := "等待导入成片"
			if len(items) > 0 {
				pendingSize := "0 B"
				if pendingBytes > 0 {
					pendingSize = formatMaterialSize(pendingBytes)
				}
				summary = fmt.Sprintf("共 %d 个 · 已发布 %d · 待发布 %s", len(items), registeredCount, pendingSize)
			}

			if a.videoUploadBusy.Get() && a.videoUploadTotal > 0 {
				transferred := min(a.videoUploadTransferred, a.videoUploadTotal)
				summary = fmt.Sprintf("本批 %d%% · %s / %s", transferred*100/a.videoUploadTotal, formatMaterialSize(transferred), formatMaterialSize(a.videoUploadTotal))
				elapsed := time.Since(a.videoUploadStarted).Seconds()
				if elapsed > 0 && transferred > 0 && transferred < a.videoUploadTotal {
					speed := float64(transferred) / elapsed
					summary += fmt.Sprintf(" · %s/s · 约 %d 秒", formatMaterialSize(int64(speed)), 1+int64(float64(a.videoUploadTotal-transferred)/speed))
				}
			}
			ui.Row().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
				studioIcon("folder").Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(dirColor))
				ui.Text(dirLabel).Style(s.FontSize(12), s.TextColor(dirColor), s.NoWrap(true))
				ui.Text("·").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				ui.Text(summary).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
			})
		})

		ui.Show(a.videoUploadBusy.Get, func() {
			ui.ButtonBase().Label("取消本批上传").Style(
				s.Height(34),
				s.Padding(0, 14),
				s.Radius(17),
				s.BorderWidth(1),
				s.BorderColor(shellInputBorder),
				s.Background(s.Transparent),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				ui.Text("取消本批上传").Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
			}).OnClick(a.cancelVideoUploadBatch)
		})

		ui.Dynamic(func() {
			busy := a.videoUploadBusy.Get()
			candidates := a.videoUploadPublishCandidates(true)
			selected := a.videoUploadSelectedSet()
			dir := a.currentVideoUploadDirectory()
			checkOnly := len(candidates) > 0
			for _, item := range candidates {
				if item.RegistrationID == "" {
					checkOnly = false
					break
				}
			}
			canPublish := !busy && len(candidates) > 0 && (checkOnly || (dir != nil && dir.CanUpload && !a.videoUploadLoading.Get()))
			label := "发布全部成片"
			if busy {
				label = "正在发布…"
			} else if checkOnly {
				label = "核对登记"
			} else if len(selected) > 0 {
				label = "发布所选成片"
			}
			ui.ButtonBase().Label(label).Style(
				s.Height(34),
				s.Padding(0, 18),
				s.Radius(17),
				s.Gap(7),
				s.Align(s.Center),
				s.Dynamic(func() s.Attr {
					if canPublish {
						return s.Of(
							s.Background(shellPrimaryPillBg),
							s.TextColor(shellPrimaryPillText),
							s.Hover(s.Background(shellPrimaryPillHover)),
						)
					}
					return s.Of(
						s.Background(shellCardBg),
						s.BorderWidth(1),
						s.BorderColor(shellCardBorder),
						s.TextColor(s.Palette.TextMuted),
					)
				}),
				s.Dynamic(a.interactiveCursorAttr),
			).Disabled(func() bool { return !canPublish }).Children(func() {
				textColor := s.Palette.TextMuted
				if canPublish {
					textColor = shellPrimaryPillText
				}
				studioIcon("upload").Style(s.Width(14), s.Height(14), s.TextColor(textColor))
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(textColor), s.NoWrap(true))
			}).OnClick(func() {
				a.startVideoUploadPublish("")
			})
		})
	})
}

func videoUploadStateBadge(item videoUploadQueueItem) (string, s.Color) {
	switch item.State {
	case "queued":
		return "等待上传", s.Palette.TextMuted
	case "waiting_admission":
		return "申请许可中", s.Palette.Accent
	case "uploading":
		if item.SizeBytes > 0 {
			pct := item.UploadedBytes * 100 / item.SizeBytes
			if pct > 100 {
				pct = 100
			}
			return fmt.Sprintf("上传中 %d%%", pct), s.Palette.Accent
		}
		return "上传中", s.Palette.Accent
	case "validating":
		return "等待登记", s.Palette.Accent
	case "unconfirmed":
		return "待确认", shellDangerSoftText
	case "registered":
		if item.ResourceID > 0 {
			return fmt.Sprintf("已登记 #%d", item.ResourceID), s.Hex("#22c55e")
		}
		return "已登记", s.Hex("#22c55e")
	case "failed":
		return "上传失败", shellDangerSoftText
	case "aborted":
		return "已取消", s.Palette.TextMuted
	default:
		return "待发布", s.Palette.TextMuted
	}
}

func (a *App) videoUploadInspectorPane(containerSize ui.Reader[ui.Size]) {
	ui.Column().Style(
		s.Height(s.Fill),
		s.NoShrink(true),
		s.BorderWidth(0, 0, 0, 1),
		s.BorderColor(shellHairline),
		s.Background(shellCanvasBg),
		s.Dynamic(func() s.Attr {
			width := containerSize.Get().Width
			if width > 0 && width < videoUploadCompactBreakpoint {
				return s.Width(videoUploadInspectorCompact)
			}
			return s.Width(videoUploadInspectorWidth)
		}),
	).Children(func() {
		a.videoUploadInspectorHeader()
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				a.videoUploadInspectorDirectorySection()
				a.videoUploadInspectorTagsSection()
				ui.Box().Style(s.Width(s.Fill), s.Padding(12, 18, 22, 18)).Children(func() {
					ui.Text("每个成片至少选择一个标签，发布完成后自动进入成片审核。").Style(
						s.FontSize(11),
						s.TextColor(s.Palette.TextMuted),
					)
				})
			})
		})
	})
}

func (a *App) videoUploadInspectorHeader() {
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Padding(0, 18),
		s.Align(s.Center),
		s.Gap(10),
		s.NoShrink(true),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(shellHairline),
		a.videoUploadHeaderHeightAttr(),
	).Children(func() {
		ui.Dynamic(func() {
			editable := a.videoUploadEditableTargets(true)
			iconName := "sliders"
			title := "发布配置"
			meta := ""
			if len(editable) > 1 {
				iconName = "tag"
				title = fmt.Sprintf("已选 %d 项", len(editable))
				meta = "批量编辑"
			} else if len(editable) == 1 {
				iconName = "video"
				title = editable[0].FileName
				meta = formatMaterialSize(editable[0].SizeBytes)
			}
			studioIcon(iconName).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			ui.Text(title).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Semibold), s.NoWrap(true))
			if meta != "" {
				ui.Text(meta).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
			}
		})
	})
}

func (a *App) videoUploadInspectorDirectorySection() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(14, 18),
		s.Gap(10),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(shellHairline),
	).Children(func() {
		ui.Dynamic(func() {
			snap := a.videoUploadWorkspace.Get()
			dir := a.currentVideoUploadDirectory()
			busy := a.videoUploadBusy.Get()
			loading := a.videoUploadLoading.Get()

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text("目标目录").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				ui.Spacer()
				if loading {
					ui.Text("加载中…").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				} else if dir != nil {
					badge := "可上传"
					color := s.Palette.Accent
					if !dir.CanUpload {
						badge = "不可上传"
						color = shellDangerSoftText
					}
					ui.Text(badge).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(color))
				}
			})

			dirButtonText := "选择成片目标目录"
			if dir != nil {
				if dir.RelativePath != "" {
					dirButtonText = dir.RelativePath
				} else {
					dirButtonText = dir.Name
				}
			} else if loading {
				dirButtonText = "正在读取成片目录…"
			}

			ui.ButtonBase().Label("选择成片目标目录").Style(
				s.Width(s.Fill),
				s.Height(34),
				s.Padding(0, 10),
				s.Radius(9),
				s.BorderWidth(1),
				s.BorderColor(shellCardBorder),
				s.Background(shellCardBg),
				s.Hover(s.Background(shellCanvasHover)),
				s.Justify(s.SpaceBetween),
				s.Align(s.Center),
				s.Gap(8),
				s.Dynamic(a.interactiveCursorAttr),
			).Disabled(func() bool { return busy || loading || snap == nil || len(snap.Directories) == 0 }).Children(func() {
				ui.Row().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).Children(func() {
					studioIcon("folder").Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
					ui.Text(dirButtonText).Style(s.FontSize(12), s.NoWrap(true))
				})
				studioIcon("chevron-down").Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			}).OnClick(func() {
				a.videoUploadDirMenuOpen.Set(!a.videoUploadDirMenuOpen.Peek())
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.ButtonBase().Label("新建子目录").Style(
					s.Height(24),
					s.Padding(0, 8),
					s.Radius(6),
					s.Gap(5),
					s.Align(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Disabled(func() bool { return busy || dir == nil || !dir.CanCreateChild }).Children(func() {
					studioIcon("folder-plus").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
					ui.Text("新建子目录").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				}).OnClick(func() {
					a.videoUploadCreateOpen.Set(!a.videoUploadCreateOpen.Peek())
					a.videoUploadDirMenuOpen.Set(false)
				})

				ui.ButtonBase().Label("返回默认目录").Style(
					s.Height(24),
					s.Padding(0, 8),
					s.Radius(6),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Disabled(func() bool { return busy || snap == nil || snap.DefaultDirectoryID >= 0 }).Children(func() {
					ui.Text("返回默认目录").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				}).OnClick(func() {
					if snap != nil && snap.DefaultDirectoryID < 0 {
						a.videoUploadDirID.Set(snap.DefaultDirectoryID)
						a.videoUploadDirMenuOpen.Set(false)
					}
				})
			})

			if a.videoUploadDirMenuOpen.Get() && snap != nil && len(snap.Directories) > 0 {
				a.videoUploadDirectoryTreeList(snap, dir)
			}

			if a.videoUploadCreateOpen.Get() {
				a.videoUploadCreateDirForm()
			}
		})
	})
}

func (a *App) videoUploadDirectoryTreeList(snap *videoUploadWorkspaceSnapshot, dir *VideoUploadDirectory) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.MaxHeight(200),
		s.Padding(4),
		s.Radius(9),
		s.BorderWidth(1),
		s.BorderColor(shellPopoverBorder),
		s.Background(shellCardBg),
	).Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(190)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for _, item := range snap.Directories {
					option := item
					active := dir != nil && dir.ID == option.ID
					leftPad := float32(8 + option.Depth*14)
					ui.ButtonBase().Label("目录："+option.Name).Style(
						s.Width(s.Fill),
						s.Padding(6, 8, 6, leftPad),
						s.Radius(6),
						s.Justify(s.SpaceBetween),
						s.Align(s.Center),
						s.Dynamic(func() s.Attr {
							if active {
								return s.Background(shellCanvasActive)
							}
							return s.Of(s.Background(s.Transparent), s.Hover(s.Background(shellCanvasHover)))
						}),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							studioIcon("folder").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
							ui.Text(option.Name).Style(s.FontSize(12), s.NoWrap(true))
						})
						if !option.CanUpload {
							ui.Text("不可上传").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						} else if active {
							studioIcon("check").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Accent))
						}
					}).OnClick(func() {
						a.videoUploadDirID.Set(option.ID)
						a.videoUploadDirMenuOpen.Set(false)
						a.videoUploadError.Set("")
					})
				}
			})
		})
	})
}

func (a *App) videoUploadCreateDirForm() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(10),
		s.Radius(9),
		s.BorderWidth(1),
		s.BorderColor(shellCardBorder),
		s.Background(shellCardBg),
		s.Gap(8),
	).Children(func() {
		ui.TextInput(a.videoUploadCreateName).Placeholder("输入新子目录名称").OnSubmit(a.submitCreateVideoUploadDir).Label("输入新子目录名称").Style(
			s.Width(s.Fill),
			s.Height(30),
			s.Padding(0, 9),
			s.Radius(7),
			s.FontSize(12),
			s.BorderWidth(1),
			s.BorderColor(shellInputBorder),
			s.Background(shellCanvasBg),
		)
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(6)).Children(func() {
			ui.ButtonBase().Label("取消创建目录").Style(
				s.Height(26),
				s.Padding(0, 10),
				s.Radius(6),
				s.Background(s.Transparent),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				ui.Text("取消").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}).OnClick(func() {
				a.videoUploadCreateOpen.Set(false)
				a.videoUploadCreateName.Set("")
			})
			ui.ButtonBase().Label("确认创建目录").Style(
				s.Height(26),
				s.Padding(0, 12),
				s.Radius(6),
				s.Background(shellPrimaryPillBg),
				s.TextColor(shellPrimaryPillText),
				s.Hover(s.Background(shellPrimaryPillHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Disabled(a.videoUploadCreateBusy.Get).Children(func() {
				ui.Text("创建目录").Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(shellPrimaryPillText))
			}).OnClick(a.submitCreateVideoUploadDir)
		})
	})
}

func (a *App) videoUploadInspectorTagsSection() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(14, 18),
		s.Gap(12),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(shellHairline),
	).Children(func() {
		ui.Dynamic(func() {
			snap := a.videoUploadWorkspace.Get()
			editable := a.videoUploadEditableTargets(true)
			common := sharedVideoUploadTags(editable)
			commonSet := make(map[string]bool, len(common))
			for _, id := range common {
				commonSet[id] = true
			}
			busy := a.videoUploadBusy.Get()
			disabled := busy || len(editable) == 0 || snap == nil || len(snap.TagGroups) == 0

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text("成片标签").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				if len(common) > 0 {
					ui.Text(fmt.Sprintf("%d", len(common))).Style(s.FontSize(11), s.TextColor(s.Palette.Accent))
				}
				ui.Spacer()
				if len(common) > 0 && !busy {
					ui.ButtonBase().Label("清空公共标签").Style(
						s.Height(22),
						s.Padding(0, 7),
						s.Radius(6),
						s.Background(s.Transparent),
						s.Hover(s.Background(shellCanvasHover)),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						ui.Text("清空").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}).OnClick(a.clearVideoUploadCommonTags)
				}
			})

			if a.videoUploadLoading.Get() && snap == nil {
				ui.Text("正在读取成片标签…").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				return
			}
			if snap == nil || len(snap.TagGroups) == 0 {
				ui.Text("暂无可选成片标签，请点击顶部刷新。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				return
			}

			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(32),
				s.Padding(0, 10),
				s.Gap(7),
				s.Align(s.Center),
				s.Radius(16),
				s.Background(shellCardBg),
				s.BorderWidth(1),
				s.BorderColor(shellCardBorder),
			).Children(func() {
				studioIcon("search").Style(s.Width(13), s.Height(13), s.Shrink(0), s.TextColor(s.Palette.TextMuted))
				ui.TextInput(a.videoUploadTagSearch).Placeholder("搜索成片标签…").Label("搜索成片标签").Style(
					s.Grow(1),
					s.Width(0),
					s.Height(28),
					s.Padding(0),
					s.FontSize(12),
					s.BorderWidth(0),
					s.Background(s.Transparent),
				)
				ui.ButtonBase().Label("清除标签搜索").Style(
					s.Width(18),
					s.Height(18),
					s.Shrink(0),
					s.Radius(9),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Hidden(func() bool {
					return strings.TrimSpace(a.videoUploadTagSearch.Get()) == ""
				}).Children(func() {
					studioIcon("close").Style(s.Width(10), s.Height(10), s.TextColor(s.Palette.TextMuted))
				}).OnClick(func() {
					a.videoUploadTagSearch.Set("")
				})
			})

			keyword := strings.ToLower(strings.TrimSpace(a.videoUploadTagSearch.Get()))
			tagLabels := videoUploadTagLabelMap(snap)
			matchedAny := false

			if len(common) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
					for _, id := range common {
						tagID := id
						label := tagLabels[tagID]
						if label == "" {
							label = "标签 #" + tagID
						}
						ui.ButtonBase().Label("取消标签："+label).Style(
							s.Height(24),
							s.Padding(0, 9),
							s.Radius(12),
							s.Gap(5),
							s.Align(s.Center),
							s.Background(shellPrimaryPillBg),
							s.TextColor(shellPrimaryPillText),
							s.Hover(s.Background(shellPrimaryPillHover)),
							s.Dynamic(a.interactiveCursorAttr),
						).Disabled(func() bool { return disabled }).Children(func() {
							ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(shellPrimaryPillText), s.NoWrap(true))
							studioIcon("close").Style(s.Width(10), s.Height(10), s.TextColor(shellPrimaryPillText))
						}).OnClick(func() {
							a.toggleVideoUploadTag(tagID)
						})
					}
				})
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				for _, group := range snap.TagGroups {
					var options []MaterialTagOption
					selectedInGroup := 0
					for _, opt := range group.Options {
						if commonSet[opt.ID] {
							selectedInGroup++
						}
						if keyword == "" || strings.Contains(strings.ToLower(opt.Label), keyword) || strings.Contains(strings.ToLower(group.Name), keyword) {
							options = append(options, opt)
						}
					}
					if len(options) == 0 {
						continue
					}
					matchedAny = true
					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text(group.Name).Style(
								s.FontSize(11),
								s.FontWeight(s.Medium),
								s.TextColor(s.Palette.TextMuted),
							)
							if selectedInGroup > 0 {
								ui.Text(fmt.Sprintf("%d", selectedInGroup)).Style(
									s.FontSize(10),
									s.FontWeight(s.Semibold),
									s.TextColor(s.Palette.Accent),
								)
							}
						})
						ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
							for _, opt := range options {
								option := opt
								active := commonSet[option.ID]
								ui.ButtonBase().Label("成片标签："+option.Label).Style(
									s.Height(26),
									s.Padding(0, 9),
									s.Radius(8),
									s.Dynamic(func() s.Attr {
										if active {
											return s.Of(s.Background(shellCanvasActive))
										}
										return s.Of(
											s.Background(s.Transparent),
											s.Hover(s.Background(shellCanvasHover)),
										)
									}),
									s.Dynamic(a.interactiveCursorAttr),
								).Disabled(func() bool { return disabled }).Children(func() {
									textColor := s.Palette.TextMuted
									weight := s.Regular
									if active {
										textColor = s.Palette.Text
										weight = s.Medium
									}
									ui.Text(option.Label).Style(s.FontSize(12), s.FontWeight(weight), s.TextColor(textColor), s.NoWrap(true))
								}).OnClick(func() {
									a.toggleVideoUploadTag(option.ID)
								})
							}
						})
					})
				}
			})

			if keyword != "" && !matchedAny {
				ui.Text("没有匹配的成片标签").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}
