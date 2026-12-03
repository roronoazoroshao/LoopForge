import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';
import {readFileSync} from 'node:fs';
const read=path=>readFileSync(new URL('../../web/'+path,import.meta.url),'utf8');

test('bot write modes render Vietnamese while keeping canonical option values',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const html=app.evaluate('botWriteFieldHTML({channel:"wecom",writeApproval:"auto"})');
 const el=app.document.createElement('div');el.innerHTML=html;
 assert.match(el.textContent,/Quyền thực thi/);
 assert.match(el.textContent,/Truy vấn chỉ đọc/);
 assert.match(el.textContent,/Tự động thực thi/);
 assert.deepEqual([...el.querySelectorAll('option')].map(x=>x.value),['readonly','confirm','auto']);
 assert.equal(el.querySelector('select').value,'auto');
});
test('RSI pending proposal controls and default release status are Vietnamese',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const html=app.evaluate('evoSOPCalloutHTML({workflowId:"wf",enabled:true,stage:"optimize",activeProposal:{id:"p",status:"pending",summary:{passed:true,fixed:2},candidateContent:"raw",autoReleaseBlocked:"raw reason"}})');
 assert.match(html,/Cấu hình nghiệm thu bằng một câu/);
 assert.match(html,/Xem thay đổi lần này/);
 assert.match(html,/raw reason/);
 const disabled=app.evaluate('evoSOPCalloutHTML({enabled:false})');
 assert.match(disabled,/Đã tắt tiến hóa tự động của LOOP này/);
 assert.doesNotMatch(disabled,/[\u3400-\u9fff]/);
});
test('standalone Bot approval and knowledge authorization load existing locale before scripts',()=>{
 for(const [p,s] of [['bot-approve.html','/bot-approve.js'],['knowledge-oauth-done.html','/knowledge-oauth-done.js']]){
  const html=read(p);let previous=-1;
  for(const src of ['/boot.js','/i18n-en.js','/i18n-vi.js','/i18n.js',s]){const i=html.indexOf('src="'+src+'"');assert.ok(i>previous,p+' '+src);previous=i;}
 }
});

test('RSI known API reasons are translated without modifying rule names and provider details',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const html=app.evaluate('evoSOPCalloutHTML({workflowId:"wf",enabled:true,stage:"monitor",pendingRuns:10,batchSize:10,autoBlockReason:"项目今日 RSI Token 预算已用尽（15 / 10）"})');
 assert.match(html,/Đã dùng hết ngân sách token RSI của dự án hôm nay/);
 const reason=value=>app.evaluate('evoSOPReasonCopy('+JSON.stringify(value)+')');
 assert.equal(reason('项目今日 RSI Token 预算已用尽（15 / 10）'),'Đã dùng hết ngân sách token RSI của dự án hôm nay (15 / 10)');
 assert.match(reason('该 SOP 未配置结果验收规则，按安全策略仅限人工发布'),/chỉ cho phép phát hành thủ công/);
 const rule='查看完整提案 <custom>';
 const value='结果验收规则「'+rule+'」在最近 3 次历史成功运行上均未通过（0/3），已暂停后台自动优化，请先调整结果验收规则';
 assert.match(reason(value),/Quy tắc nghiệm thu “查看完整提案 <custom>”/);
 assert.match(reason(value),/0\/3/);
 assert.equal(reason('未知诊断：原文'),'未知诊断：原文');
 const sleeping=reason('连续 3 次优化未产生有效收益，已自动休眠 7 天（可随时手动重新开启）：未知诊断');
 assert.match(sleeping,/tạm nghỉ 7 ngày/);assert.match(sleeping,/未知诊断$/);
});

test('hidden Bot field and RSI trace accessibility labels are Vietnamese',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const el=app.document.createElement('div');el.innerHTML=app.evaluate('botCorpFieldHTML({channel:"dingtalk",tenantState:"locked",tenantExpected:"ding-custom"})');
 assert.match(el.querySelector('[name="tenantKey"]').placeholder,/CorpId trong Thông tin doanh nghiệp/);
 assert.equal(el.querySelector('[name="tenantKey"]').value,'ding-custom');
 el.innerHTML=app.evaluate('evoSOPScoreTraceHTML([], {})');
 assert.equal(el.querySelector('section').getAttribute('aria-label'),'Truy vết sự kiện tính điểm quy trình');
});
