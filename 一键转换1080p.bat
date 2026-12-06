@echo off
chcp 65001 >nul
title 批量图片转 1080p (Go)
cd /d "%~dp0"

if not exist "%~dp0image1080.exe" (
    echo [提示] 未找到 image1080.exe，正在编译...
    where go >nul 2>&1
    if errorlevel 1 (
        echo [错误] 未找到 Go 编译器。请安装 Go 1.27+ 或直接使用已编译好的 exe。
        pause
        exit /b 1
    )
    go build -o image1080.exe ./cmd/image1080
    if errorlevel 1 ( pause & exit /b 1 )
)

echo ============================================
echo   批量图片转 1920x1080  (JPG/PNG, 单张≤5MB)
echo ============================================
echo.
"%~dp0image1080.exe" %*
echo.
echo 完成！结果已保存到源目录下的 1080p 文件夹。
pause
