module.exports = {
  apps: [
    {
      name: 'xindownloader',
      script: './xindownloader',
      cwd: '/home/downloader',
      instances: 1,
      exec_mode: 'fork',
      env: {
        PORT: 3005
      }
    }
  ]
};
