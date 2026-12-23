(() => {
  'use strict';
  const $ = id => document.getElementById(id);
  const config = window.RESEARCH_CONFIG;
  const key = `retrotech-research:${config.reportId}`;
  const load = () => { try { return JSON.parse(localStorage.getItem(key)) || {}; } catch { return {}; } };
  let saved = load(), anchors = [], jobs = [], selected = saved.anchorId || '', parentId = '', active = null;
  let timer, busy = false, messageSignature = '', additionSignature = '', ruleSignature = '', initialized = false, connected = false, refreshing = false;
  let catalog = null, loadingModels = false, catalogJSON = '', modelsLoadedAt = 0;
  const canSend = () => connected && !busy && !active && !!catalog;
  const rules = new Map();
  const save = patch => { saved = {...saved, ...patch}; try { localStorage.setItem(key, JSON.stringify(saved)); } catch {} };
  const el = (tag, text, cls) => { const n = document.createElement(tag); if (text != null) n.textContent = text; if (cls) n.className = cls; return n; };
  const button = (text, fn) => { const b = el('button', text); b.type = 'button'; b.addEventListener('click', fn); return b; };
  const showError = message => { const box=$('research-error');box.hidden=!message;box.replaceChildren();if(message)box.append(el('span',message),button('오류 알림 닫기',()=>showError(''))); };
  const openPanel = open => { document.body.classList.toggle('research-open', open); $('research-toggle').setAttribute('aria-expanded', String(open)); $('research-panel').hidden = !open; save({open}); };
  openPanel(saved.open ?? (innerWidth > 1100));
  $('research-toggle').onclick = () => openPanel($('research-panel').hidden);
  $('research-close').onclick = () => openPanel(false);
  const canConnect = location.protocol === 'file:' || (location.protocol === 'http:' && location.origin === config.origin);
  const connection = (ok, message) => {
    connected = ok;
    $('research-connection').dataset.state = ok ? 'connected' : 'disconnected';
    $('research-connection').textContent = message || (ok ? '연결됨 · 이 사이드바에서 조사할 수 있습니다' : '로컬 연결 프로그램에 연결되지 않았습니다');
    $('research-offline').hidden = ok;
    $('research-connected').hidden = !ok && !initialized;
    $('research-send').disabled = !canSend();
    $('research-cancel').disabled = !ok;
    $('research-apply-skills').disabled = !ok;
  };
  if (!canConnect) { connection(false, '로컬에 저장된 HTML 파일에서 열어 주세요.'); return; }
  $('research-retry').onclick = () => refresh();
  // The llm-gateway's list fills the menus (GET /api/models): a tier by default,
  // or "직접 선택" for a model and effort. A saved choice they no longer offer
  // falls back to the default.
  const DIRECT = 'direct', providerName = p => ({claude:'Claude', codex:'Codex'}[p] || p);
  const option = (value, text) => { const o = el('option', text); o.value = value; return o; };
  const restore = (id, value) => { const ok = [...$(id).options].some(o => o.value === value); if (ok) $(id).value = value; return ok; };
  const modelKey = m => `${m.provider}:${m.model}`;
  const tierLabel = id => catalog?.tiers.find(t => t.id === id)?.label || id || '';
  function fillEfforts() {
    const m = catalog?.models.find(m => modelKey(m) === $('research-model').value), keep = $('research-effort').value || saved.effort;
    $('research-effort').replaceChildren(...(m?.efforts || []).map(e => option(e, e)));
    if (!restore('research-effort', keep)) restore('research-effort', 'high');
    showPick();
  }
  function showPick() {
    const direct = $('research-tier').value === DIRECT, t = catalog?.tiers.find(t => t.id === $('research-tier').value);
    $('research-model-knob').hidden = !direct;
    $('research-effort-knob').hidden = !direct || !$('research-effort').options.length;
    $('research-tier-hint').textContent = !t ? '' : t.candidates.length ? t.candidates.join(' → ') : '이 등급의 모델을 이 Mac에서 쓸 수 없습니다.';
  }
  // loadModels fetches the gateway's list; force refetches one already loaded
  // and redraws only when it changed. Picks are restored from the saved state.
  async function loadModels(force = false) {
    if ((catalog && !force) || loadingModels) return;
    loadingModels = true;
    try {
      const next = await api('/api/models'), json = JSON.stringify(next);
      modelsLoadedAt = Date.now();
      if (json === catalogJSON) return;
      catalog = next; catalogJSON = json;
      $('research-tier').replaceChildren(...catalog.tiers.map(t => option(t.id, `${t.label} · ${t.candidates[0] || '쓸 수 없음'}`)), option(DIRECT, '직접 선택'));
      $('research-model').replaceChildren(...catalog.models.map(m => option(modelKey(m), `${providerName(m.provider)} · ${m.label}${m.isNew ? ' · 새 모델' : ''}`)));
      if (!restore('research-tier', saved.tier)) restore('research-tier', catalog.defaultTier);
      restore('research-model', saved.model);
      fillEfforts();
    } catch (e) {
      catalog = null; catalogJSON = '';
      $('research-tier').replaceChildren(option('', 'llm-gateway에 연결하지 못했습니다'));
      $('research-tier-hint').textContent = e.message;
    } finally { loadingModels = false; $('research-send').disabled = !canSend(); }
  }
  // Coming back to the report refetches the list (at most every 30 s), so a
  // model the gateway learned about while the page stayed open shows up.
  const refreshModels = () => { if (document.visibilityState === 'visible' && connected && Date.now() - modelsLoadedAt > 30000) loadModels(true); };
  addEventListener('focus', refreshModels);
  document.addEventListener('visibilitychange', refreshModels);
  function choice() {
    if ($('research-tier').value !== DIRECT) return {tier: $('research-tier').value};
    const [provider, model] = $('research-model').value.split(':');
    return {provider, model, effort: $('research-effort').value};
  }
  // What answered (older jobs: what was asked for, or the tier).
  const pickLabel = j => { const a = j.answered?.model ? j.answered : j.request; return a.model ? [a.model, a.effort].filter(Boolean).join(' / ') : tierLabel(j.request.tier); };
  $('research-question').value = saved.draft || '';
  $('research-tier').onchange = () => { save({tier: $('research-tier').value}); showPick(); };
  $('research-model').onchange = () => { save({model: $('research-model').value}); fillEfforts(); };
  $('research-effort').onchange = () => save({effort: $('research-effort').value});
  $('research-question').oninput = () => save({draft: $('research-question').value});
  async function api(path, data) {
    const controller = new AbortController(), timeout = setTimeout(() => controller.abort(), 6000);
    try {
      const headers = {'X-RetroTech-Token':config.browserToken};
      const options = {headers,signal:controller.signal,credentials:'omit'};
      if (data !== undefined) { options.method='POST';headers['Content-Type']='application/json';headers['X-RetroTech-Request']='1';options.body=JSON.stringify(data); }
      const response = await fetch(new URL(path,config.origin),options);
      const value = await response.json();
      if (!response.ok) throw new Error(value.error || `요청 실패 (${response.status})`);
      return value;
    } finally { clearTimeout(timeout); }
  }
  function tab(name) {
    document.querySelectorAll('[data-tab]').forEach(b => b.setAttribute('aria-selected', String(b.dataset.tab === name)));
    ['chat','additions','skills'].forEach(t => $(`research-${t}`).hidden = name !== t);
    $('research-form').hidden = name !== 'chat';
  }
  document.querySelectorAll('[data-tab]').forEach(b => b.onclick = () => tab(b.dataset.tab));
  function select(id, scroll = false, parent = '') {
    const a = anchors.find(a => a.id === id); if (!a) return;
    selected = id; parentId = parent;
    $('research-chapter').value = a.chapterId;
    $('research-selected').textContent = $(id)?.textContent || a.text;
    $('research-clear-parent').hidden = !parentId;
    document.querySelectorAll('[data-research-anchor]').forEach(p => p.classList.toggle('research-target', p.id === id));
    if (scroll) $(id).scrollIntoView({behavior:'smooth', block:'center'});
    save({anchorId:id}); renderMessages();
  }
  $('research-clear-parent').onclick = () => select(selected);
  $('research-chapter').onchange = () => select(anchors.find(a => a.chapterId === $('research-chapter').value)?.id, true);
  $('research-all-chats').onchange = renderMessages;
  document.querySelector('article.prose').addEventListener('click', event => {
    if (event.target.closest('a,button')) return;
    const p = event.target.closest('[data-research-anchor]'); if (p) select(p.id);
  });
  document.querySelector('article.prose').addEventListener('focusin', event => {
    if (event.target.matches('[data-research-anchor]')) select(event.target.id);
  });
  document.addEventListener('click', event => {
    const b = event.target.closest('[data-open-job]'); if (!b) return;
    const j = jobs.find(j => j.id === b.dataset.openJob); if (!j) return;
    select(j.request.anchorId, false, j.id); openPanel(true); tab('chat');
    $(`research-message-${j.id}`)?.scrollIntoView({block:'nearest'});
  });
  function follow(j) { select(j.request.anchorId, false, j.id); tab('chat'); openPanel(true); $('research-question').focus(); }
  function jump(j) { const target = $(`research-add-${j.id}`) || $(j.request.anchorId); target?.scrollIntoView({behavior:'smooth',block:'start'}); if(innerWidth <= 1100) openPanel(false); }
  function renderMessages() {
    const box = $('research-messages'), previousScroll = box.scrollTop;
    const a = anchors.find(a => a.id === selected);
    const visible = jobs.filter(j => $('research-all-chats').checked || j.chapterId === a?.chapterId);
    // refresh() comes by every few seconds. Redrawing the same messages would
    // drop the text selected in an answer and the keyboard focus.
    const signature = JSON.stringify([catalogJSON, visible]);
    if (signature === messageSignature) return;
    messageSignature = signature;
    box.replaceChildren();
    if (!visible.length) box.append(el('p','이 장면에서 궁금한 것을 물어보세요. 답변과 원문 출처가 본문 옆에 쌓입니다.','research-empty'));
    for (const j of visible) {
      const card = el('div',null,'research-message'); card.id = `research-message-${j.id}`;
      card.append(el('div',j.request.question,'question'));
      const reply = el('div',null,'answer');
      const label = {running:'조사 중',queued:'대기 중',failed:'조사 실패',cancelled:'취소됨',completed:'본문 저장 완료'}[j.status];
      reply.append(el('small',`${label} · ${pickLabel(j)}`));
      reply.append(el('p', j.error || j.result?.answer || j.progress));
      const actions = el('div',null,'message-actions');
      actions.append(button('원래 장면', () => { select(j.request.anchorId,true); if(innerWidth<=1100)openPanel(false); }));
      if (j.status === 'completed') {
        actions.append(button(j.hidden ? '추가 내용은 숨김 상태' : '본문의 추가 내용',() => jump(j)));
        actions.append(button('이어서 질문',() => follow(j)));
      } else if (j.status === 'failed' || j.status === 'cancelled') {
        actions.append(button('질문 다시 작성',() => {select(j.request.anchorId); $('research-question').value=j.request.question;save({draft:j.request.question});$('research-question').focus();}));
      }
      reply.append(actions); card.append(reply); box.append(card);
    }
    box.scrollTop = previousScroll;
  }
  function readingMark() {
    const nodes = [...document.querySelectorAll('[data-research-anchor],.research-addition')];
    const n = nodes.find(n => n.getBoundingClientRect().bottom > 0);
    return n ? {id:n.id,top:n.getBoundingClientRect().top} : null;
  }
  function restoreMark(mark) { const n = mark && $(mark.id); if(n) scrollTo({top:scrollY+n.getBoundingClientRect().top-mark.top,behavior:'instant'}); }
  function renderAdditions() {
    const completed = jobs.filter(j => j.status === 'completed');
    $('research-count').textContent = completed.filter(j => !j.hidden).length;
    const signature = JSON.stringify(completed.map(j => [j.id,j.hidden,j.updatedAt]));
    if(signature === additionSignature) return;
    additionSignature = signature;
    const mark = readingMark();
    document.querySelectorAll('.research-addition').forEach(n => n.remove());
    const tails = new Map();
    for(const j of completed.filter(j => !j.hidden && j.html)) {
      const template = document.createElement('template');
      // Only server-rendered, escaped report markup enters this HTML sink.
      template.innerHTML = j.html;
      const node = template.content.firstElementChild, target = tails.get(j.request.anchorId) || $(j.request.anchorId);
      if(node && target) { target.after(node); tails.set(j.request.anchorId,node); }
    }
    restoreMark(mark);
    const box = $('research-addition-list'); box.replaceChildren();
    if(!completed.length)box.append(el('p','완료된 조사가 여기에 모입니다.','research-empty'));
    for(const j of completed) {
      const card = el('div',null,'research-addition-card');
      card.append(el('strong',j.result.title),el('p',j.request.question));
      card.append(button('내용으로 이동',()=>jump(j)),button('원래 장면',()=>{select(j.request.anchorId,true);if(innerWidth<=1100)openPanel(false);}));
      card.append(button(j.hidden?'본문에 다시 표시':'본문에서 숨기기',async()=>{try{await api('/api/visibility',{id:j.id,hidden:!j.hidden});await refresh();}catch(e){showError(e.message);}}));
      box.append(card);
    }
  }
  function renderRules() {
    const candidates = jobs.filter(j => j.status === 'completed' && j.result.learning.rule);
    const signature = JSON.stringify(candidates.map(j=>[j.id,j.appliedRule]));
    if(signature===ruleSignature)return;ruleSignature=signature;
    const box=$('research-rule-list');box.replaceChildren();
    if(!candidates.length)box.append(el('p','추가 조사에서 발견한 빈틈과 다음 조사의 점검 질문이 여기에 모입니다.','research-empty'));
    for(const j of candidates) {
      const entry=rules.get(j.id)||{rule:saved.rules?.[j.id]||j.result.learning.rule,selected:false};rules.set(j.id,entry);
      const card=el('div',null,'research-rule-card'), label=el('label'), check=document.createElement('input');
      check.type='checkbox';check.checked=entry.selected;
      check.onchange=()=>entry.selected=check.checked;
      label.append(check,document.createTextNode(` ${j.result.title}`));
      const area=document.createElement('textarea');area.rows=4;area.maxLength=1200;area.value=entry.rule;area.setAttribute('aria-label',`${j.result.title} 조사 규칙`);
      area.oninput=()=>{entry.rule=area.value;save({rules:Object.fromEntries([...rules].map(([id,v])=>[id,v.rule]))});};
      card.append(label,el('p',`발견한 빈틈 · ${j.result.learning.gap}`),area);
      if(j.appliedRule)card.append(el('small','스킬에 반영됨 · 규칙을 고쳐 추가 반영할 수도 있습니다.'));
      box.append(card);
    }
  }
  $('research-apply-skills').onclick = async () => {
    const selections=[...rules].filter(([,v])=>v.selected).map(([jobId,v])=>({jobId,rule:v.rule}));
    if(!selections.length){$('research-skill-status').textContent='반영할 규칙을 먼저 선택해 주세요.';return;}
    $('research-apply-skills').disabled=true;
    try {const result=await api('/api/skills/apply',{rules:selections});for(const v of rules.values())v.selected=false;$('research-skill-status').textContent=`${result.applied}개 규칙을 로컬 RetroTech 스킬에 반영했습니다. 이전 스킬은 보고서의 .research/skill-backups에 보관했습니다.`;await refresh();}
    catch(e){showError(e.message);}finally{$('research-apply-skills').disabled=false;}
  };
  $('research-form').onsubmit = async event => {
    event.preventDefault();if(!canSend())return;
    busy=true;$('research-send').disabled=true;showError('');
    try {await api('/api/jobs',{anchorId:selected,question:$('research-question').value,...choice(),parentId});$('research-question').value='';save({draft:''});await refresh();}
    catch(e){showError(e.message);}finally{busy=false;$('research-send').disabled=!canSend();}
  };
  $('research-cancel').onclick=async()=>{if(!active)return;try{await api('/api/cancel',{id:active.id});$('research-run-status').textContent='조사를 취소하고 있습니다.';}catch(e){showError(e.message);}};
  async function refresh() {
    if (refreshing) return;
    refreshing=true;clearTimeout(timer);
    try {
      const data=await api('/api/state');
      if(data.reportId!==config.reportId)throw new Error('다른 보고서의 연결입니다. 이 폴더의 실행기를 실행하고 HTML을 새로 고쳐 주세요.');
      anchors=data.anchors;jobs=data.state.jobs;connection(true);
      if(!initialized){
        const chapters=new Map(anchors.map(a=>[a.chapterId,a.chapterTitle]));
        for(const [id,title]of chapters){const option=el('option',title);option.value=id;$('research-chapter').append(option);}
        select(anchors.some(a=>a.id===selected)?selected:anchors[0]?.id);
      }
      active=jobs.find(j=>j.status==='running'||j.status==='queued')||null;
      $('research-send').disabled=!canSend();
      loadModels();
      $('research-cancel').hidden=!active;
      $('research-run-status').textContent=active?active.progress:'결과는 선택한 문단 뒤에 추가됩니다.';
      renderMessages();renderAdditions();renderRules();
      if(!initialized){initialized=true;if(!location.hash && saved.reading)restoreMark(saved.reading);}
      timer=setTimeout(refresh,active?1500:4000);
    } catch(e){connection(false, e instanceof TypeError || e.name==='AbortError' ? undefined : e.message);timer=setTimeout(refresh,5000);}
    finally {refreshing=false;}
  }
  let scrollTimer;
  addEventListener('scroll',()=>{clearTimeout(scrollTimer);scrollTimer=setTimeout(()=>{if(initialized)save({reading:readingMark()});},200);},{passive:true});
  refresh();
})();
