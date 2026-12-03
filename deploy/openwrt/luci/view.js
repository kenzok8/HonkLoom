'use strict';
'require view';

return view.extend({
	render: function() {
		var host = window.location.hostname || '127.0.0.1';
		var proto = window.location.protocol === 'https:' ? 'https:' : 'http:';
		var url = proto + '//' + host + ':2027/';

		var styleText = [
			'.hl-wrap{display:flex;flex-direction:column;gap:12px;padding:4px 0 12px}',
			'.hl-bar{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;padding:2px 2px 0}',
			'.hl-brand{display:inline-flex;align-items:center;gap:9px;min-width:0}',
			'.hl-logo{width:24px;height:24px;object-fit:contain;display:block;flex-shrink:0}',
			'.hl-title{font-size:15px;font-weight:600;letter-spacing:-0.015em;line-height:1.2}',
			'.hl-sub{font-size:12px;opacity:0.58;margin-left:2px}',
			'.hl-actions{display:inline-flex;align-items:center;gap:8px}',
			'.hl-btn{display:inline-flex;align-items:center;gap:5px;height:31px;padding:0 13px;border-radius:999px;font-size:12.5px;font-weight:500;text-decoration:none !important;cursor:pointer;border:1px solid rgba(128,128,138,0.26);background:rgba(128,128,138,0.12);color:inherit !important;line-height:1;transition:background .15s ease,border-color .15s ease,transform .08s ease;box-shadow:none !important}',
			'.hl-btn:hover{background:rgba(128,128,138,0.22);border-color:rgba(128,128,138,0.38)}',
			'.hl-btn:active{transform:scale(0.98)}',
			'.hl-btn-primary{background:#0a84ff;border-color:transparent;color:#ffffff !important}',
			'.hl-btn-primary:hover{background:#0071e3;border-color:transparent;color:#ffffff !important}',
			'.hl-frame-shell{position:relative;border-radius:16px;overflow:hidden;border:1px solid rgba(128,128,138,0.2);box-shadow:0 12px 32px rgba(0,0,0,0.16);background:transparent}',
			'.hl-frame{display:block;width:100%;height:calc(100vh - 152px);min-height:640px;border:0;background:transparent}'
		].join('\n');

		var frame = E('iframe', {
			'id': 'hl-panel-frame',
			'class': 'hl-frame',
			'src': url,
			'title': 'HonkLoom 控制面板'
		});

		var refreshBtn = E('button', {
			'type': 'button',
			'class': 'hl-btn',
			'click': function() {
				frame.src = url;
			}
		}, '刷新');

		return E('div', { 'class': 'hl-wrap' }, [
			E('style', {}, styleText),
			E('div', { 'class': 'hl-bar' }, [
				E('div', { 'class': 'hl-brand' }, [
					E('img', { 'class': 'hl-logo', 'src': url + 'logo.png', 'alt': 'HonkLoom' }),
					E('span', { 'class': 'hl-title' }, 'HonkLoom'),
					E('span', { 'class': 'hl-sub' }, '独立控制台')
				]),
				E('div', { 'class': 'hl-actions' }, [
					refreshBtn,
					E('a', {
						'class': 'hl-btn hl-btn-primary',
						'href': url,
						'target': '_blank',
						'rel': 'noopener noreferrer'
					}, '全屏打开 ↗')
				])
			]),
			E('div', { 'class': 'hl-frame-shell' }, [ frame ])
		]);
	},
	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
