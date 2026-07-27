#!/usr/bin/env python3
"""
模型下载脚本 - 支持多个镜像源重试
"""

import time
import os
import sys
from sentence_transformers import CrossEncoder

def download_model_with_retries(model_name, max_retries=5):
    """使用多个镜像源尝试下载模型"""
    
    # 镜像源列表（按优先级排序）
    mirror_sources = [
        "https://hf-mirror.com",  # 镜像1: hf-mirror
        "https://modelscope.cn",  # 镜像2: ModelScope
        "https://hf.co",          # 镜像3: HF 镜像
        "https://huggingface.co", # 镜像4: 官方源（放在最后作为兜底）
    ]
    
    for attempt in range(1, max_retries + 1):
        print(f"[Attempt {attempt}/{max_retries}] Trying to download model...")
        
        for mirror_idx, mirror_url in enumerate(mirror_sources, 1):
            print(f"  Using mirror {mirror_idx}/{len(mirror_sources)}: {mirror_url}")
            
            try:
                # 设置当前镜像源
                os.environ["HF_ENDPOINT"] = mirror_url
                # 设置超时时间（5分钟）
                os.environ["HF_HUB_DOWNLOAD_TIMEOUT"] = "300"
                
                print(f"  Downloading '{model_name}'...")
                
                # 尝试加载模型（这会触发下载）
                model = CrossEncoder(model_name)
                
                print(f"  ✓ Model downloaded successfully from {mirror_url}!")
                return model
                
            except Exception as e:
                print(f"  ✗ Failed with {mirror_url}: {type(e).__name__}: {e}")
                
                if mirror_idx < len(mirror_sources):
                    print(f"    Trying next mirror in 2 seconds...")
                    time.sleep(2)
        
        if attempt < max_retries:
            wait_time = attempt * 10  # 递增等待时间
            print(f"All mirrors failed. Waiting {wait_time}s before retry...")
            time.sleep(wait_time)
    
    raise Exception(f"Failed to download model after {max_retries} attempts")

if __name__ == "__main__":
    model_name = os.getenv("MODEL_NAME", "BAAI/bge-reranker-base")
    
    try:
        print(f"Starting model download: {model_name}")
        download_model_with_retries(model_name)
        print("Model preparation complete.")
        sys.exit(0)
    except Exception as e:
        print(f"FATAL: Model download failed: {e}")
        sys.exit(1)
