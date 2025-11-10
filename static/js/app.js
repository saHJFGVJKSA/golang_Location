// 使用立即执行函数表达式(IIFE)封装所有代码，避免全局变量污染
(() => {
  // 简化document.querySelector的调用
  const qs = (sel) => document.querySelector(sel);
  
  // 获取页面元素引用
  const statusEl = qs('#status');        // 状态显示元素
  const coordsEl = qs('#coords');        // 坐标显示元素
  const btnLocate = qs('#btn-locate');   // 获取定位按钮
  const btnCheckin = qs('#btn-checkin'); // 提交签到按钮
  const noteEl = qs('#note');            // 备注输入框

  // 存储最近获取的位置信息
  let lastPosition = null;
  
  // 地图相关变量
  let map, markersLayer, currentMarker;

  // 设置状态显示文本
  function setStatus(text) { 
    if (statusEl) statusEl.textContent = text; 
  }
  
  // 设置坐标显示文本
  function setCoordsText(pos) {
    if (!coordsEl) return;
    if (!pos) { 
      coordsEl.textContent = '坐标：-'; 
      return; 
    }
    const { latitude, longitude, accuracy } = pos.coords;
    coordsEl.textContent = `坐标：${latitude.toFixed(6)}, ${longitude.toFixed(6)}  精度：${Math.round(accuracy)}m`;
  }

  // 获取用户地理位置
  async function locate() {
    setStatus('正在获取定位... 请允许浏览器访问位置信息');
    btnLocate.disabled = true;
    try {
      // 使用Promise包装geolocation API，设置高精度、超时等选项
      const pos = await new Promise((resolve, reject) => {
        if (!navigator.geolocation) return reject(new Error('当前浏览器不支持定位'));
        navigator.geolocation.getCurrentPosition(resolve, reject, {
          enableHighAccuracy: true,  // 启用高精度
          timeout: 10000,            // 10秒超时
          maximumAge: 0,             // 不使用缓存位置
        });
      });
      lastPosition = pos;
      setCoordsText(pos);
      setStatus('定位成功，可以提交签到');
      btnCheckin.disabled = false;
    } catch (err) {
      console.error(err);
      setStatus('定位失败：' + (err.message || String(err)));
    } finally {
      btnLocate.disabled = false;
    }
  }

  // 提交签到信息
  async function checkin() {
    if (!lastPosition) { 
      setStatus('请先获取定位'); 
      return; 
    }
    btnCheckin.disabled = true;
    setStatus('正在提交...');
    const { latitude, longitude, accuracy } = lastPosition.coords;
    
    // 构造请求体
    const body = {
      latitude,
      longitude,
      accuracy,
      note: noteEl?.value?.trim() || undefined,
    };
    
    try {
      // 发送POST请求到签到API
      const res = await fetch('/api/checkin', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      if (!res.ok) throw new Error('提交失败 ' + res.status);
      const data = await res.json();
      setStatus('提交成功，记录ID：' + data.id);
      await refreshList();
      
      // 在地图上标注当前位置
      if (map && lastPosition) {
        const { latitude, longitude } = lastPosition.coords;
        const latlng = [latitude, longitude];
        if (!currentMarker) {
          currentMarker = L.marker(latlng, { title: '本次签到' }).addTo(map);
        } else {
          currentMarker.setLatLng(latlng);
        }
        map.setView(latlng, Math.max(map.getZoom(), 15));
      }
    } catch (err) {
      console.error(err);
      setStatus('提交失败：' + (err.message || String(err)));
    } finally {
      btnCheckin.disabled = false;
    }
  }

  // 刷新签到记录列表
  async function refreshList() {
    const container = document.getElementById('list');
    if (!container) return;
    
    // 从全局配置获取列表限制数量，默认20条
    const limit = (window.__APP_CONFIG__ && window.__APP_CONFIG__.listLimit) || 20;
    
    // 获取签到记录列表
    const res = await fetch('/api/list?limit=' + limit);
    const items = await res.json();
    
    // 渲染列表内容
    container.innerHTML = items.map(row => `
      <div style="padding:8px 0; border-bottom:1px dashed var(--border);">
        <div><strong>${new Date(row.CreatedAt).toLocaleString()}</strong></div>
        <div class="mono">lat=${row.Latitude.toFixed(6)} lng=${row.Longitude.toFixed(6)} acc=${row.Accuracy?.Float64 ?? ''}</div>
        <div>${row.Note?.String ?? ''}</div>
      </div>
    `).join('');

    // 绘制地图标记
    if (map) {
      markersLayer.clearLayers();
      const bounds = [];
      items.forEach(row => {
        const latlng = [row.Latitude, row.Longitude];
        if (Number.isFinite(latlng[0]) && Number.isFinite(latlng[1])) {
          const m = L.marker(latlng, { title: new Date(row.CreatedAt).toLocaleString() });
          m.bindPopup(`
            <div class="mono">${row.Latitude.toFixed(6)}, ${row.Longitude.toFixed(6)}</div>
            <div>时间：${new Date(row.CreatedAt).toLocaleString()}</div>
            <div>备注：${row.Note?.String ?? ''}</div>
          `);
          markersLayer.addLayer(m);
          bounds.push(latlng);
        }
      });
      if (bounds.length > 0) {
        map.fitBounds(bounds, { padding: [24, 24] });
      }
    }
  }

  // 为获取定位按钮添加点击事件监听器
  btnLocate?.addEventListener('click', locate);
  
  // 为提交签到按钮添加点击事件监听器
  btnCheckin?.addEventListener('click', checkin);
  
  // 初始化地图
  const mapEl = document.getElementById('map');
  if (mapEl && window.L) {
    // 创建Leaflet地图实例
    map = L.map(mapEl, { zoomControl: true });
    
    // 检测系统是否使用深色主题
    const dark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
    
    // 根据主题选择不同的地图瓦片图层
    const tileUrl = dark
      ? 'https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png'
      : 'https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png';
    const tileAttr = dark
      ? '&copy; OpenStreetMap & CARTO'
      : '&copy; OpenStreetMap contributors';
      
    // 添加瓦片图层到地图
    L.tileLayer(tileUrl, { attribution: tileAttr, maxZoom: 19 }).addTo(map);
    
    // 创建标记图层组并添加到地图
    markersLayer = L.layerGroup().addTo(map);
    
    // 设置地图初始视图：大致中国区域
    map.setView([30, 104], 4);
  }

  // 页面加载完成后刷新列表
  refreshList();
})();