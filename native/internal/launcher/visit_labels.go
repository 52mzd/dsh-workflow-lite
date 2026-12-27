//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strconv"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
)

// VisitMeta describes one observation. A project can have two active clients,
// and the latest client need not have run any of the earlier steps.
type VisitMeta struct {
	Host   string
	Review int
}

func visitMeta(p Project, position int) VisitMeta {
	if position < 0 || position >= len(p.Recent) || len(p.RecentMeta) != len(p.Recent) ||
		len(p.RecentAt) != len(p.Recent) || p.RecentAt[position] <= 0 {
		return VisitMeta{}
	}
	return p.RecentMeta[position]
}

func visitClient(p Project, position int) string {
	return clientName(visitMeta(p, position).Host)
}

func clientName(host string) string {
	return client.Lookup(host).Name
}

func reviewLabel(round int) string {
	switch round {
	case 1:
		return "初审"
	case 2:
		return "复审"
	}
	if round > 2 {
		return "第" + strconv.Itoa(round) + "轮"
	}
	return ""
}

func visitTitle(p Project, position int) string {
	if position < 0 || position >= len(p.Recent) {
		return ""
	}
	step := p.Recent[position]
	title := stepTitle(step)
	if step.ID == "2.2" && title == "审查" {
		if label := reviewLabel(visitMeta(p, position).Review); label != "" {
			return label
		}
	}
	return title
}
