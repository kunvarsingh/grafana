## 100.0.1 (2026-12-14)

### 🚀 Features

- **Slider:** Forward data attributes to the slider handles ([#140395](https://github.com/grafana/grafana/pull/140395))
- **Legend:** Support sorting in list mode ([#137470](https://github.com/grafana/grafana/pull/137470))
- **Notebooks:** Add create presentation and exec summary page actions ([#138528](https://github.com/grafana/grafana/pull/138528))
- **Table:** Detect JSON strings when inspecting cell values ([#136868](https://github.com/grafana/grafana/pull/136868))

### 🩹 Fixes

- **stat:** safely center contents to prevent title disappearing ([#140323](https://github.com/grafana/grafana/pull/140323))
- **TimeSeries:** Fix missing y-axis labels for large values with IEC units ([#137993](https://github.com/grafana/grafana/pull/137993), [#115853](https://github.com/grafana/grafana/issues/115853))

# 100.0.0 (2026-12-11)

### 🚀 Features

- ⚠️ **@grafana/ui:** move Grafana packages to peerDependencies ([#139733](https://github.com/grafana/grafana/pull/139733))

### ⚠️ Breaking Changes

- **@grafana/ui:** move Grafana packages to peerDependencies ([#139733](https://github.com/grafana/grafana/pull/139733))
  @grafana/data, @grafana/e2e-selectors, @grafana/i18n and @grafana/schema are now peer dependencies of @grafana/ui. Install them alongside @grafana/ui.
