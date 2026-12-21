package ai

import "strconv"

// CPUOnlyEnv hides GPUs from CUDA/ROCm frameworks (PyTorch, TensorFlow,
// ONNX Runtime GPU builds) and sizes the common CPU thread pools.
func CPUOnlyEnv(threads int) map[string]string {
	t := strconv.Itoa(threads)
	return map[string]string{
		"CUDA_VISIBLE_DEVICES": "-1",
		"HIP_VISIBLE_DEVICES":  "-1",
		"OMP_NUM_THREADS":      t,
		"MKL_NUM_THREADS":      t,
		"OPENBLAS_NUM_THREADS": t,
		"NUMEXPR_NUM_THREADS":  t,
		"LLAMA_ARG_THREADS":    t,
	}
}
