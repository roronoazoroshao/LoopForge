import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';
const get=(lang,exact=false)=>{const w={},c=vm.createContext({window:w});vm.runInContext(readFileSync(new URL('../../web/i18n-'+lang+'.js',import.meta.url),'utf8'),c);return exact?w.LF_I18N_EXACT_VI:w[lang==='vi'?'LF_I18N_VI':'LF_I18N_EN'];};
test('project, schedule, account and TAPD errors have exact Vietnamese copy',()=>{
 const dict=get('vi');
 for(const [source,want] of Object.entries({
  '项目不存在或已删除':'Không tìm thấy dự án hoặc dự án đã bị xóa.',
  'TAPD 同步未配置':'Chưa cấu hình đồng bộ TAPD.',
  'AI 定时任务必须填写提示词':'Tác vụ AI theo lịch phải có prompt.',
  '没有该项目的定时任务访问权限':'Bạn không có quyền truy cập tác vụ theo lịch của dự án này.',
  'syncTarget 只能是 local、gongfeng 或 tapd':'syncTarget chỉ được là local, gongfeng hoặc tapd.',
 })){assert.equal(dict[source],want)}
 // Exact-only UI messages are intentionally excluded from broad substring replacement
 // to avoid changing user-provided labels and executable CLI instructions.
 const exact=get('vi',true), english=get('en');
 assert.deepEqual(Object.keys(english).filter(key=>!Object.hasOwn(dict,key)&&!Object.hasOwn(exact,key)),[], 'no platform translation key is lost');
 assert.equal(Object.hasOwn(dict,'需要预装 ZCode CLI'),false,'CLI text must not enter fragment translator');
 assert.equal(exact['需要预装 ZCode CLI'],'Cần cài đặt trước ZCode CLI');
});
