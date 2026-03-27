from setuptools import setup, find_packages

setup(
    name="logwatch-sdk",
    version="0.1.0",
    description="Python SDK for the LogWatch log aggregation platform",
    packages=find_packages(),
    python_requires=">=3.9",
    install_requires=["requests>=2.28"],
    extras_require={
        "async": ["httpx>=0.24"],
    },
)
