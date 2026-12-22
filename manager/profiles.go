package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The top-level settings and subscription.yaml remain the active runtime
// configuration. Only source-specific fields belong in a saved profile.
type profile struct {
	ID, Name, Type, URL, Path string
	Conversion                string `json:",omitempty"`
	Hours                     int
	Updated                   int64
}

var profileID = regexp.MustCompile("^[A-Z2-7]{26}$")

func (a app) profileCache(id string) string { return a.data + "/sources/" + id + ".yaml" }

func (s settings) index(id string) int {
	return slices.IndexFunc(s.Profiles, func(p profile) bool { return p.ID == id })
}

func (s settings) checkProfiles() error {
	seen := map[string]bool{}
	for _, p := range s.Profiles {
		if !profileID.MatchString(p.ID) || seen[p.ID] || p.Type == "none" || p.Name == "" {
			return errors.New("订阅列表数据无效")
		}
		seen[p.ID] = true
		if err := (settings{Port: 7890, Type: p.Type, URL: p.URL, Path: p.Path, Hours: p.Hours}).validate(); err != nil {
			return err
		}
	}
	if s.ActiveID != "" && !seen[s.ActiveID] {
		return errors.New("当前订阅不存在")
	}
	return nil
}

func (s *settings) selectProfile(p profile) {
	s.ActiveID, s.Type, s.URL, s.Path, s.Hours = p.ID, p.Type, p.URL, p.Path, p.Hours
}

func (s settings) sourceName(kind, link string) string {
	base := map[string]string{"snapshot": "本地快照", "local": "NAS 文件", "remote": "远程订阅"}[kind]
	if u, err := url.Parse(link); err == nil && u.Hostname() != "" {
		base = u.Hostname()
	}
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s (%d)", base, i)
		}
		if !slices.ContainsFunc(s.Profiles, func(p profile) bool { return p.Name == name }) {
			return name
		}
	}
}

// Import 2.x/3.0 settings and changes from the fnOS wizard. A different
// address is a new profile, never an implicit replacement of another source.
func (s *settings) syncProfile() {
	if s.Type == "none" {
		s.ActiveID = ""
		return
	}
	i := s.index(s.ActiveID)
	if i >= 0 {
		old := s.Profiles[i]
		if old.Type == s.Type && old.URL == s.URL && old.Path == s.Path {
			s.Profiles[i].Hours = s.Hours
			return
		}
	}
	p := profile{ID: rand.Text(), Name: s.sourceName(s.Type, s.URL), Type: s.Type, URL: s.URL, Path: s.Path, Hours: s.Hours}
	s.Profiles = append(s.Profiles, p)
	s.ActiveID = p.ID
}

// Never serialize a stored URL, local path, or YAML to the browser.
func (s settings) publicProfiles() []object {
	out := make([]object, 0, len(s.Profiles))
	for _, p := range s.Profiles {
		host := ""
		if u, e := url.Parse(p.URL); e == nil {
			host = u.Hostname()
		}
		out = append(out, object{"id": p.ID, "name": p.Name, "type": p.Type, "host": host, "hours": p.Hours, "updated": p.Updated, "conversion": p.Conversion})
	}
	return out
}

func (a app) checkCandidate(cfg []byte) error {
	file := a.runFile("candidate.yaml")
	if err := atomicWrite(file, cfg); err != nil {
		return err
	}
	defer os.Remove(file)
	return a.check(file)
}

// Metadata-only edits and inactive subscriptions never reload the active core.
// Validate new inactive content with the same renderer and mihomo check.
func (a app) saveProfile(s settings, p profile, raw []byte) error {
	if err := s.checkProfiles(); err != nil {
		return err
	}
	raw, report, err := normalizeSubscription(raw)
	if err != nil {
		return err
	}
	if raw != nil {
		s.Profiles[s.index(p.ID)].Conversion = report
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if raw == nil {
		return atomicWrite(a.settings(), data)
	}
	candidate := s
	candidate.selectProfile(p)
	cfg, err := a.render(candidate, raw)
	if err != nil {
		return err
	}
	if err = a.checkCandidate(cfg); err != nil {
		return err
	}
	path := a.profileCache(p.ID)
	previous, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err = atomicWrite(path, raw); err != nil {
		return err
	}
	if err = atomicWrite(a.settings(), data); err != nil {
		return errors.Join(err, writeFiles([]change{{path, previous}}))
	}
	if report != "" {
		a.event("info", "订阅", "本地转换完成 · "+report)
	}
	return nil
}

func (a app) changeProfile(s settings, in action) error {
	i := s.index(in.ID)
	if in.Action != "profile-add" && in.Action != "profile-pause" && i < 0 {
		return errors.New("订阅不存在，请刷新列表")
	}
	var p profile
	if i >= 0 {
		p = s.Profiles[i]
	}
	var raw []byte
	var err error
	switch in.Action {
	case "profile-delete":
		if p.ID == s.ActiveID {
			return errors.New("请先切换到其他订阅或停用当前订阅")
		}
		s.Profiles = slices.Delete(s.Profiles, i, i+1)
		if err = a.saveProfile(s, p, nil); err != nil {
			return err
		}
		if err = os.Remove(a.profileCache(p.ID)); err != nil && !os.IsNotExist(err) {
			return errors.New("订阅已移除，缓存清理失败")
		}
		return nil
	case "profile-pause":
		if s.ActiveID == "" || s.ActiveID != in.ID {
			return errors.New("当前订阅已变更，请刷新后重试")
		}
		s.selectProfile(profile{Type: "none"})
	case "profile-switch":
		if p.ID == s.ActiveID {
			return nil
		}
		s.selectProfile(p)
		raw, err = os.ReadFile(a.profileCache(p.ID))
		if err != nil || len(raw) == 0 || len(raw) > maxSub {
			return errors.New("订阅缓存不可用，请刷新或重新上传后再切换")
		}
	case "profile-add", "profile-edit", "profile-refresh":
		add := in.Action == "profile-add"
		if add {
			if in.Source == "remote" {
				link := strings.TrimSpace(in.URL)
				if scheme := nodeScheme(link); scheme != "" && scheme != "http" && scheme != "https" {
					in.Source, in.Content = "snapshot", link
				}
			}
			if in.Source != "remote" && in.Source != "snapshot" {
				return errors.New("请选择远程订阅、上传文件或粘贴内容")
			}
			p = profile{ID: rand.Text(), Type: in.Source}
		}
		refresh := in.Action == "profile-refresh"
		if !refresh {
			name := strings.TrimSpace(in.Name)
			if name == "" || utf8.RuneCountInString(name) > 64 || strings.ContainsAny(name, "\r\n") {
				return errors.New("请填写 1 至 64 个字符的订阅名称")
			}
			for _, other := range s.Profiles {
				if other.ID != p.ID && strings.EqualFold(name, other.Name) {
					return errors.New("订阅名称已存在")
				}
			}
			p.Name = name
			if p.Type == "remote" {
				p.Hours = in.Hours
				if link := strings.TrimSpace(in.URL); link != "" {
					p.URL = subscriptionURL(link)
					refresh = true
				}
			}
		}
		candidate := s
		candidate.selectProfile(p)
		if err = candidate.validate(); err != nil {
			return err
		}
		switch {
		case p.Type == "snapshot":
			if refresh {
				return errors.New("请上传文件或粘贴内容来更新快照")
			}
			if add || in.Content != "" {
				raw = []byte(in.Content)
			}
		case add || refresh:
			raw, err = subscription(candidate)
			if err != nil {
				return err
			}
		}
		if raw != nil {
			if len(raw) == 0 || len(raw) > maxSub {
				return errors.New("请选择非空且不超过 16 MiB 的订阅文件")
			}
			p.Updated = time.Now().Unix()
		}
		if add {
			s.Profiles = append(s.Profiles, p)
		} else {
			s.Profiles[i] = p
		}
		if p.ID != s.ActiveID && !(add && (in.Activate || len(s.Profiles) == 1)) {
			return a.saveProfile(s, p, raw)
		}
		s.selectProfile(p)
		if raw == nil {
			return a.saveProfile(s, p, nil)
		}
	default:
		return errors.New("不支持的订阅操作")
	}
	live := a.live()
	if err = a.apply(s, raw, live); err != nil {
		return err
	}
	if !live && a.running() {
		return a.retry()
	}
	return nil
}

// The canonical cache and the profile copy participate in the same rollback
// as settings and config. Switching does not change the last download time.
func (a app) syncProfileCache(s *settings, raw []byte, report string) (*change, error) {
	s.syncProfile()
	if err := s.checkProfiles(); err != nil {
		return nil, err
	}
	i := s.index(s.ActiveID)
	if i < 0 {
		return nil, nil
	}
	path := a.profileCache(s.ActiveID)
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if report != "" || !bytes.Equal(old, raw) {
		s.Profiles[i].Conversion = report
	}
	if bytes.Equal(old, raw) {
		return nil, nil
	}
	s.Profiles[i].Updated = time.Now().Unix()
	return &change{path, raw}, nil
}
