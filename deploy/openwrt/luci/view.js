'use strict';
'require view';

return view.extend({
	render: function() {
		var host = window.location.hostname || '127.0.0.1';
		var proto = window.location.protocol === 'https:' ? 'https:' : 'http:';
		var url = proto + '//' + host + ':2027/';

		return E('div', { 'class': 'cbi-section', 'style': 'padding:16px' }, [
			E('div', {
				'style': 'display:flex;align-items:center;justify-content:space-between;margin-bottom:12px;gap:12px;flex-wrap:wrap'
			}, [
				E('div', {}, [
					E('h2', { 'style': 'margin:0;font-size:18px' }, 'HonkLoom 控制面板'),
					E('p', { 'style': 'margin:4px 0 0;opacity:0.72;font-size:13px' }, '默认运行于独立端口 :2027，支持独立全屏访问。')
				]),
				E('a', {
					'class': 'btn cbi-button cbi-button-apply',
					'href': url,
					'target': '_blank',
					'rel': 'noopener noreferrer'
				}, '在新窗口打开 HonkLoom ↗')
			]),
			E('iframe', {
				'src': url,
				'style': 'width:100%;height:78vh;border:1px solid rgba(128,128,128,0.22);border-radius:12px;background:transparent'
			})
		]);
	},
	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
