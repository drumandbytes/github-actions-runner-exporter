package collector

import (
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/billing"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/fetch"
)

// Billing exposes the billing.Summary; registered only when GITHUB_BILLING is on.
type Billing struct {
	fetcher         *fetch.Fetcher[billing.Summary]
	includedMinutes int

	up, minutes, gross, net, included *prometheus.Desc
}

// NewBilling builds the collector. includedMinutes is the plan's monthly quota; 0 leaves its gauge out.
func NewBilling(f *fetch.Fetcher[billing.Summary], includedMinutes int, ttl, maxStale time.Duration) *Billing {
	note := fmt.Sprintf(" Current calendar month (UTC) to date. Polled every %s.", ttl)
	d := func(name, help string, labels ...string) *prometheus.Desc {
		return prometheus.NewDesc(prometheus.BuildFQName(namespace, "billing", name), help, labels, nil)
	}
	labels := []string{"repo", "visibility", "sku"}
	return &Billing{
		fetcher:         f,
		includedMinutes: includedMinutes,
		up:              d("up", upHelp("billing", maxStale)),
		minutes: d("actions_minutes", "Actions minutes used, as reported: no OS multiplier, public repos' free minutes included."+note,
			labels...),
		gross:    d("actions_gross_amount_dollars", "Actions usage at list price, storage included."+note, labels...),
		net:      d("actions_net_amount_dollars", "Actions amount actually billed, after included usage and discounts."+note, labels...),
		included: d("actions_included_minutes", "The plan's monthly included Actions minutes, as set in GITHUB_BILLING_INCLUDED_MINUTES."),
	}
}

func (b *Billing) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{b.up, b.minutes, b.gross, b.net, b.included} {
		ch <- d
	}
}

func (b *Billing) Collect(ch chan<- prometheus.Metric) {
	if b.includedMinutes > 0 {
		ch <- prometheus.MustNewConstMetric(b.included, prometheus.GaugeValue, float64(b.includedMinutes))
	}
	s, err := b.fetcher.Get()
	if err != nil {
		ch <- prometheus.MustNewConstMetric(b.up, prometheus.GaugeValue, 0)
		return
	}
	ch <- prometheus.MustNewConstMetric(b.up, prometheus.GaugeValue, 1)

	for _, u := range s.Usage {
		g := func(d *prometheus.Desc, v float64) {
			ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, u.Repo, u.Visibility, u.SKU)
		}
		if u.HasMinutes {
			g(b.minutes, u.Minutes)
		}
		g(b.gross, u.GrossAmount)
		g(b.net, u.NetAmount)
	}
}
