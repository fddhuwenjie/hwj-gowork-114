/* 城市燃气管网第三方施工保护与恢复供气服务 - 前端脚本 */
(function () {
  "use strict";

  var ACTOR = "web-operator";

  function api(method, path, body) {
    var opts = {
      method: method,
      headers: { "Content-Type": "application/json", "X-Actor": ACTOR }
    };
    if (body !== undefined && body !== null) {
      opts.body = JSON.stringify(body);
    }
    return fetch(path, opts).then(function (resp) {
      return resp.json().then(function (data) {
        if (!resp.ok) {
          var msg = (data && data.error) ? data.error.message : ("HTTP " + resp.status);
          var err = new Error(msg);
          err.data = data;
          throw err;
        }
        return data;
      });
    });
  }

  function toast(msg, kind) {
    var el = document.getElementById("toast");
    el.textContent = msg;
    el.className = "toast " + (kind || "ok");
    setTimeout(function () { el.className = "toast hidden"; }, 3500);
  }

  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }

  function fmtTime(s) {
    if (!s) return "-";
    var d = new Date(s);
    return isNaN(d) ? s : d.toLocaleString("zh-CN", { hour12: false });
  }

  var STATUS_LABELS = {
    draft: "草稿", filed: "已备案", approved: "已审批", briefed: "已交底",
    excavating: "开挖中", repairing: "修复中", testing: "试压中",
    restore_review: "复气复核", restored: "已复气", closed: "已关闭", cancelled: "已取消",
    planned: "已计划", confirmed: "已确认", active: "进行中", ended: "已结束",
    open: "待处理", processing: "处理中", resolved: "已解决",
    reviewing: "复核中", issued: "已签发", approved_permit: "复核通过"
  };

  function label(s) { return STATUS_LABELS[s] || s; }

  /* ---------- 视图切换 ---------- */
  document.querySelectorAll(".tab").forEach(function (tab) {
    tab.addEventListener("click", function () {
      document.querySelectorAll(".tab").forEach(function (t) { t.classList.remove("active"); });
      document.querySelectorAll(".view").forEach(function (v) { v.classList.remove("active"); });
      tab.classList.add("active");
      document.getElementById("view-" + tab.dataset.view).classList.add("active");
    });
  });

  /* ---------- 健康检查 ---------- */
  function refreshHealth() {
    api("GET", "/healthz").then(function () {
      var el = document.getElementById("health");
      el.textContent = "服务正常";
      el.className = "badge badge-ok";
    }).catch(function () {
      var el = document.getElementById("health");
      el.textContent = "服务异常";
      el.className = "badge badge-err";
    });
  }

  /* ---------- 施工审批 ---------- */
  var currentProject = null;

  function loadProjects() {
    var status = document.getElementById("approval-status").value;
    var url = "/api/v1/projects?limit=50" + (status ? "&status=" + status : "");
    api("GET", url).then(function (data) {
      var tbody = document.querySelector("#project-table tbody");
      tbody.innerHTML = "";
      data.items.forEach(function (p) {
        var tr = document.createElement("tr");
        tr.innerHTML =
          "<td>" + p.id + "</td><td>" + esc(p.code) + "</td><td>" + esc(p.name) + "</td>" +
          "<td>" + esc(p.contractor) + "</td><td>" + esc(p.risk_level) + "</td>" +
          '<td><span class="status-chip">' + label(p.status) + "</span></td>" +
          "<td>" + fmtTime(p.start_at) + " ~ " + fmtTime(p.end_at) + "</td>" +
          '<td><button class="btn btn-small" data-id="' + p.id + '">详情</button></td>';
        tr.querySelector("button").addEventListener("click", function () { loadProjectDetail(p.id); });
        tbody.appendChild(tr);
      });
    }).catch(function (e) { toast(e.message, "error"); });
  }

  function loadProjectDetail(id) {
    Promise.all([
      api("GET", "/api/v1/projects/" + id),
      api("GET", "/api/v1/projects/" + id + "/impact"),
      api("GET", "/api/v1/projects/" + id + "/measures")
    ]).then(function (rs) {
      var p = rs[0], impacts = rs[1].items || [], measures = rs[2].items || [];
      currentProject = p;
      var html = "<b>" + esc(p.name) + "</b>（" + esc(p.code) + "） 状态：" + label(p.status) +
        "  版本：" + p.version + "<br>" +
        "施工方：" + esc(p.contractor) + "　风险等级：" + esc(p.risk_level) +
        "　影响冻结：" + (p.impact_frozen ? "是" : "否") + "<br>" +
        "影响区段：" + (impacts.length ? impacts.map(function (i) {
          return "#" + i.segment_id + " " + esc(i.segment_code) + "(" + i.impact_level + ")";
        }).join("，") : "未计算") + "<br>" +
        "保护措施：" + (measures.length ? measures.map(function (m) {
          return (m.done ? "✅" : "⬜") + esc(m.name);
        }).join("　") : "未实例化") + "<br><br>";
      html += renderProjectActions(p);
      document.getElementById("project-detail").innerHTML = html;
      bindProjectActions(p);
    }).catch(function (e) { toast(e.message, "error"); });
  }

  function renderProjectActions(p) {
    var acts = [];
    if (p.status === "draft" || p.status === "filed") {
      acts.push('<button class="btn btn-small" data-act="file">提交备案</button>');
      acts.push('<button class="btn btn-small" data-act="impact">计算影响区段</button>');
    }
    if (p.status === "filed") {
      acts.push('规则版本ID:<input id="approve-rv" type="number" style="width:70px">');
      acts.push('<select id="approve-risk"><option value="low">low</option><option value="medium" selected>medium</option><option value="high">high</option><option value="critical">critical</option></select>');
      acts.push('<button class="btn btn-small btn-primary" data-act="approve">审批冻结</button>');
    }
    if (p.status === "approved") {
      acts.push('<button class="btn btn-small" data-act="briefing">创建交底并确认</button>');
    }
    if (p.status === "briefed") {
      acts.push('<button class="btn btn-small btn-primary" data-act="excavate">开挖确认</button>');
    }
    return acts.join(" ");
  }

  function bindProjectActions(p) {
    document.querySelectorAll("#project-detail button[data-act]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        var act = btn.dataset.act;
        var idem = "web-" + Date.now() + "-" + Math.random().toString(36).slice(2, 8);
        var done = function (msg) { toast(msg || "操作成功"); loadProjectDetail(p.id); loadProjects(); };
        var fail = function (e) { toast(e.message, "error"); loadProjectDetail(p.id); };
        if (act === "file") {
          api("POST", "/api/v1/projects/" + p.id + "/file", { version: p.version }).then(function () { done("已备案"); }).catch(fail);
        } else if (act === "impact") {
          api("POST", "/api/v1/projects/" + p.id + "/impact/compute").then(function (r) { done("影响区段 " + r.count + " 个"); }).catch(fail);
        } else if (act === "approve") {
          var rv = parseInt(document.getElementById("approve-rv").value, 10);
          var risk = document.getElementById("approve-risk").value;
          api("POST", "/api/v1/projects/" + p.id + "/approve", { version: p.version, rule_version_id: rv, risk_level: risk })
            .then(function () { done("审批冻结完成"); }).catch(fail);
        } else if (act === "briefing") {
          api("POST", "/api/v1/briefings", { project_id: p.id, briefed_by: ACTOR, content: "管线位置与保护要求交底" })
            .then(function (b) {
              return api("POST", "/api/v1/briefings/" + b.id + "/confirm",
                { idem_key: idem, confirmed_by: ACTOR, project_version: p.version });
            }).then(function () { done("交底已确认"); }).catch(fail);
        } else if (act === "excavate") {
          api("POST", "/api/v1/projects/" + p.id + "/excavation/confirm", { version: p.version, idem_key: idem })
            .then(function (r) { done(r.duplicated ? "重复确认（幂等）" : "已进入开挖"); }).catch(fail);
        }
      });
    });
  }

  document.getElementById("approval-refresh").addEventListener("click", loadProjects);
  document.getElementById("approval-status").addEventListener("change", loadProjects);

  /* ---------- 停气窗口 ---------- */
  function loadOutages() {
    var pid = document.getElementById("outage-project-id").value;
    var url = "/api/v1/outage-windows?limit=50" + (pid ? "&project_id=" + pid : "");
    api("GET", url).then(function (data) {
      var tbody = document.querySelector("#outage-table tbody");
      tbody.innerHTML = "";
      data.items.forEach(function (w) {
        var tr = document.createElement("tr");
        var ops = "";
        if (w.status === "planned") {
          ops += '<button class="btn btn-small btn-primary" data-op="confirm">确认</button> ';
          ops += '<button class="btn btn-small" data-op="cancel">取消</button>';
        } else if (w.status === "confirmed" || w.status === "active") {
          ops += '<button class="btn btn-small" data-op="end">结束</button>';
        }
        tr.innerHTML = "<td>" + w.id + "</td><td>" + w.project_id + "</td><td>" + w.segment_id + "</td>" +
          "<td>" + fmtTime(w.planned_start) + " ~ " + fmtTime(w.planned_end) + "</td>" +
          '<td><span class="status-chip">' + label(w.status) + "</span></td><td></td>";
        var td = tr.lastElementChild;
        td.innerHTML = ops;
        td.querySelectorAll("button").forEach(function (b) {
          b.addEventListener("click", function () {
            api("POST", "/api/v1/outage-windows/" + w.id + "/" + b.dataset.op, { version: w.version })
              .then(function () { toast("操作成功"); loadOutages(); })
              .catch(function (e) { toast(e.message, "error"); });
          });
        });
        tbody.appendChild(tr);
      });
    }).catch(function (e) { toast(e.message, "error"); });
  }

  document.getElementById("outage-refresh").addEventListener("click", loadOutages);
  document.getElementById("outage-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var f = ev.target;
    api("POST", "/api/v1/outage-windows", {
      project_id: parseInt(f.project_id.value, 10),
      segment_id: parseInt(f.segment_id.value, 10),
      planned_start: new Date(f.planned_start.value).toISOString(),
      planned_end: new Date(f.planned_end.value).toISOString()
    }).then(function () { toast("停气计划已创建"); f.reset(); loadOutages(); })
      .catch(function (e) {
        var extra = (e.data && e.data.error && e.data.error.details) ? "：" + JSON.stringify(e.data.error.details) : "";
        toast(e.message + extra, "error");
      });
  });

  /* ---------- 监测异常 ---------- */
  document.getElementById("reading-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var f = ev.target;
    var body = {
      point_id: parseInt(f.point_id.value, 10),
      gas_ppm: parseFloat(f.gas_ppm.value),
      oxygen_pct: parseFloat(f.oxygen_pct.value),
      measured_at: new Date(f.measured_at.value).toISOString()
    };
    if (f.idem_key.value) body.idem_key = f.idem_key.value;
    api("POST", "/api/v1/gas-readings", body).then(function (r) {
      document.getElementById("reading-result").textContent =
        "已接收：判级=" + r.reading.status + "，迟到=" + (r.reading.is_late ? "是" : "否") +
        (r.duplicated ? "（幂等重复）" : "");
      toast("读数已接收");
    }).catch(function (e) { toast(e.message, "error"); });
  });

  function loadIncidents() {
    var pid = document.getElementById("incident-project-id").value;
    var st = document.getElementById("incident-status").value;
    var url = "/api/v1/incidents?limit=50" + (pid ? "&project_id=" + pid : "") + (st ? "&status=" + st : "");
    api("GET", url).then(function (data) {
      var tbody = document.querySelector("#incident-table tbody");
      tbody.innerHTML = "";
      data.items.forEach(function (i) {
        var tr = document.createElement("tr");
        var ops = "";
        if (i.status === "open") {
          ops += '<button class="btn btn-small" data-op="start">开始处置</button> ';
        }
        if (i.status === "open" || i.status === "processing") {
          ops += '<button class="btn btn-small btn-primary" data-op="resolve">解决</button> ';
          ops += '<button class="btn btn-small btn-danger" data-op="escalate">升级</button>';
        }
        if (i.status === "resolved") {
          ops += '<button class="btn btn-small" data-op="close">关闭</button>';
        }
        tr.innerHTML = "<td>" + i.id + "</td><td>" + i.project_id + "</td><td>" + esc(i.incident_type) + "</td>" +
          "<td>" + esc(i.level) + (i.escalated ? "↑" : "") + "</td>" +
          '<td><span class="status-chip status-' + (i.status === "open" ? "danger" : i.status === "processing" ? "warn" : "ok") + '">' + label(i.status) + "</span></td>" +
          "<td>" + esc(i.description) + "</td><td></td>";
        var td = tr.lastElementChild;
        td.innerHTML = ops;
        td.querySelectorAll("button").forEach(function (b) {
          b.addEventListener("click", function () {
            var op = b.dataset.op;
            var req;
            if (op === "escalate") {
              req = api("POST", "/api/v1/incidents/" + i.id + "/escalate", { version: i.version });
            } else {
              var resolution = op === "resolve" ? (prompt("处置说明：") || "") : "";
              req = api("POST", "/api/v1/incidents/" + i.id + "/handle", { version: i.version, action: op, resolution: resolution });
            }
            req.then(function () { toast("操作成功"); loadIncidents(); })
              .catch(function (e) { toast(e.message, "error"); });
          });
        });
        tbody.appendChild(tr);
      });
    }).catch(function (e) { toast(e.message, "error"); });
  }

  document.getElementById("incident-refresh").addEventListener("click", loadIncidents);

  /* ---------- 复气风险查询 ---------- */
  document.getElementById("precond-refresh").addEventListener("click", function () {
    var pid = document.getElementById("precond-project-id").value;
    if (!pid) { toast("请输入项目 ID", "error"); return; }
    api("GET", "/api/v1/queries/restore-preconditions?project_id=" + pid).then(function (r) {
      var html = "<b>项目 #" + pid + " 前置条件：" + (r.all_pass ? '<span class="pass-item">全部通过</span>' : '<span class="fail-item">存在未通过项</span>') + "</b><br>";
      r.items.forEach(function (it) {
        html += (it.pass ? '<span class="pass-item">✔</span> ' : '<span class="fail-item">✘</span> ') +
          esc(it.name) + " — " + esc(it.detail) + "<br>";
      });
      document.getElementById("precond-result").innerHTML = html;
    }).catch(function (e) { toast(e.message, "error"); });
  });

  document.getElementById("gaps-refresh").addEventListener("click", function () {
    api("GET", "/api/v1/queries/protection-gaps").then(function (r) {
      var items = r.items || [];
      var html = items.length ? "" : "全部进行中项目保护措施均已闭环。";
      items.forEach(function (g) {
        html += "<b>项目 #" + g.project_id + " " + esc(g.project_code) + "</b>（" + label(g.project_status) + "）缺口：";
        html += g.missing_measures.map(function (m) { return esc(m.name); }).join("，") + "<br>";
      });
      document.getElementById("gaps-result").innerHTML = html;
    }).catch(function (e) { toast(e.message, "error"); });
  });

  document.getElementById("pending-pressure-refresh").addEventListener("click", function () {
    api("GET", "/api/v1/queries/pending-pressure-segments").then(function (r) {
      var items = r.items || [];
      var html = items.length ? "" : "无待试压区段。";
      items.forEach(function (g) {
        html += "<b>项目 #" + g.project_id + " " + esc(g.project_code) + "</b> 受损区段 [" +
          g.damaged_segment_ids.join(", ") + "]，待试压 [" + g.pending_segment_ids.join(", ") + "]<br>";
      });
      document.getElementById("pending-pressure-result").innerHTML = html;
    }).catch(function (e) { toast(e.message, "error"); });
  });

  /* ---------- 启动 ---------- */
  refreshHealth();
  loadProjects();
  loadOutages();
  loadIncidents();
  setInterval(refreshHealth, 30000);
})();
