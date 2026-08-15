const http = require('http');

const testGetHome = () => {
  return new Promise((resolve, reject) => {
    http.get('http://localhost:3005/', (res) => {
      if (res.statusCode === 200) {
        console.log('✓ Home page verified');
        resolve();
      } else {
        reject(new Error(`Home page returned status ${res.statusCode}`));
      }
    });
  });
};

const testPostInfoWithoutUrl = () => {
  return new Promise((resolve, reject) => {
    const req = http.request({
      hostname: 'localhost',
      port: 3005,
      path: '/api/info',
      method: 'POST',
      headers: {
        'Content-Type': 'application/json'
      }
    }, (res) => {
      let body = '';
      res.on('data', chunk => body += chunk);
      res.on('end', () => {
        if (res.statusCode === 400 && body.includes('URL is required')) {
          console.log('✓ API validation verified');
          resolve();
        } else {
          reject(new Error(`Info API validation failed. Status: ${res.statusCode}, Body: ${body}`));
        }
      });
    });

    req.write(JSON.stringify({}));
    req.end();
  });
};

const runTests = async () => {
  try {
    await testGetHome();
    await testPostInfoWithoutUrl();
    console.log('ALL TESTS PASSED SUCCESSFULLY');
    process.exit(0);
  } catch (err) {
    console.error('TESTS FAILED:', err);
    process.exit(1);
  }
};

runTests();
