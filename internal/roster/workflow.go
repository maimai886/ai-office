package roster

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/maimai886/ai-office/assets"
	"github.com/maimai886/ai-office/internal/front"
)

// Workflow 是存起來重複用的流程順序。
type Workflow struct {
	Name  string
	Title string
	Steps []string
	Body  string
}

func workflowsDir(company string) string { return filepath.Join(company, "workflows") }

func parseWorkflow(text string) (*Workflow, error) {
	meta, body, err := front.Parse(text)
	if err != nil {
		return nil, err
	}
	w := &Workflow{Name: meta["name"], Title: meta["title"], Steps: front.List(meta["steps"]), Body: body}
	if !ValidName(w.Name) || len(w.Steps) == 0 {
		return nil, fmt.Errorf("流程範本 %q 缺少名字或步驟", w.Name)
	}
	return w, nil
}

// InstallWorkflows 建公司時複製內建範本。
func InstallWorkflows(company string) error {
	files, err := assets.FS.ReadDir("workflows")
	if err != nil {
		return err
	}
	for _, f := range files {
		data, _ := assets.FS.ReadFile("workflows/" + f.Name())
		dst := filepath.Join(workflowsDir(company), f.Name())
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if err := write(dst, data); err != nil {
			return err
		}
	}
	return nil
}

func Workflows(company string) ([]*Workflow, error) {
	files, _ := filepath.Glob(filepath.Join(workflowsDir(company), "*.md"))
	var out []*Workflow
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return out, err
		}
		w, err := parseWorkflow(string(data))
		if err != nil {
			return out, err
		}
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func GetWorkflow(company, name string) (*Workflow, error) {
	if !ValidName(name) {
		return nil, fmt.Errorf("範本名 %q 不合法", name)
	}
	data, err := os.ReadFile(filepath.Join(workflowsDir(company), name+".md"))
	if err != nil {
		return nil, fmt.Errorf("沒有流程範本 %s", name)
	}
	return parseWorkflow(string(data))
}

func SaveWorkflow(company, name, title string, steps []string) error {
	if !ValidName(name) || len(steps) == 0 {
		return fmt.Errorf("範本名 %q 不合法或沒有步驟", name)
	}
	text := front.Render([]string{"name", "title", "steps"},
		map[string]string{"name": name, "title": title, "steps": front.FormatList(steps)}, "")
	return write(filepath.Join(workflowsDir(company), name+".md"), []byte(text))
}
